package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/gongahkia/hot-cross-buns/internal/config"
	"github.com/gongahkia/hot-cross-buns/internal/extension"
	"github.com/gongahkia/hot-cross-buns/internal/sandbox"
	"github.com/gongahkia/hot-cross-buns/internal/workrun"
	"github.com/gongahkia/hot-cross-buns/internal/workspace"
)

// Chat-authored extensions are small, reviewed bundles: one instructions file
// and script tools written by the assistant. The user approves the exact
// files and bundle hash before anything is installed or enabled.

type chatExtensionTool struct {
	Name           string          `json:"name"`
	Description    string          `json:"description"`
	Parameters     json.RawMessage `json:"parameters"`
	Language       string          `json:"language"`
	Source         string          `json:"source"`
	TimeoutSeconds int             `json:"timeout_seconds,omitempty"`
}

type chatExtensionChange struct {
	Action       string              `json:"action"`
	ID           string              `json:"id"`
	Name         string              `json:"name,omitempty"`
	Description  string              `json:"description,omitempty"`
	Instructions string              `json:"instructions,omitempty"`
	Tools        []chatExtensionTool `json:"tools,omitempty"`
	Replace      bool                `json:"replace,omitempty"`
}

// ExtensionSetupReview is the exact bundle a user approves.
type ExtensionSetupReview struct {
	Setting     string              `json:"setting"`
	Action      string              `json:"action"`
	ID          string              `json:"id"`
	Name        string              `json:"name,omitempty"`
	Description string              `json:"description,omitempty"`
	Hash        string              `json:"bundle_sha256,omitempty"`
	Replaces    bool                `json:"replaces_installed,omitempty"`
	Tools       []string            `json:"tools,omitempty"`
	Files       []ExtensionFileView `json:"files,omitempty"`
	Effect      string              `json:"effect"`
}

type ExtensionFileView struct {
	Path    string `json:"path"`
	Content string `json:"content"`
}

var chatExtensionInterpreters = map[string]struct{ shebang, suffix string }{
	"python": {"#!/usr/bin/env python3", ".py"},
	"node":   {"#!/usr/bin/env node", ".js"},
	"shell":  {"#!/bin/sh", ".sh"},
}

var chatExtensionID = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,47}$`)

func (c hotCrossBunsAppController) extensionStore() (extension.Store, error) {
	return extension.DefaultStore()
}

func (c hotCrossBunsAppController) inspectExtensions() (any, error) {
	store, err := c.extensionStore()
	if err != nil {
		return nil, err
	}
	settings, err := c.settings.Load()
	if err != nil {
		return nil, err
	}
	enabled := extensionEnabled(settings.Extensions)
	installed, err := store.List()
	if err != nil {
		return nil, err
	}
	items := []map[string]any{}
	for _, item := range installed {
		tools := []string{}
		for _, tool := range item.Manifest.Tools {
			tools = append(tools, "extension_"+item.Manifest.ID+"_"+tool.Name)
		}
		items = append(items, map[string]any{"id": item.Manifest.ID, "name": item.Manifest.Name, "description": item.Manifest.Description, "enabled": enabled[item.Manifest.ID], "tools": tools, "bundle_sha256": item.Hash})
	}
	return map[string]any{"extensions": items, "note": "Enabled extensions add their instructions to chat and expose their tools in foreground chat. Every extension tool call asks for review and runs sandboxed without network or file writes."}, nil
}

func (c hotCrossBunsAppController) prepareExtensionSetup(ctx context.Context, change workrun.AppChange) (workrun.AppMutation, error) {
	var value chatExtensionChange
	if err := workrun.DecodeAppArguments(change.Value, &value); err != nil {
		return workrun.AppMutation{}, err
	}
	if !chatExtensionID.MatchString(value.ID) {
		return workrun.AppMutation{}, errors.New("extension id must be lower-case letters, digits and hyphens")
	}
	store, err := c.extensionStore()
	if err != nil {
		return workrun.AppMutation{}, err
	}
	switch value.Action {
	case "create":
		return c.prepareExtensionCreate(ctx, store, value)
	case "enable", "disable", "remove":
		if value.Name != "" || value.Description != "" || value.Instructions != "" || len(value.Tools) != 0 || value.Replace {
			return workrun.AppMutation{}, fmt.Errorf("%s takes only an extension id", value.Action)
		}
		return c.prepareExtensionState(store, value)
	default:
		return workrun.AppMutation{}, errors.New("extension_setup action must be create, enable, disable or remove")
	}
}

func (c hotCrossBunsAppController) prepareExtensionState(store extension.Store, value chatExtensionChange) (workrun.AppMutation, error) {
	installed, err := store.List()
	if err != nil {
		return workrun.AppMutation{}, err
	}
	found := false
	for _, item := range installed {
		found = found || item.Manifest.ID == value.ID
	}
	if !found {
		return workrun.AppMutation{}, fmt.Errorf("extension %q is not installed; inspect extensions first", value.ID)
	}
	effects := map[string]string{
		"enable":  "Add this extension's instructions to future chats and offer its tools. Each tool call still asks for review.",
		"disable": "Stop using this extension in future chats. Its files stay installed so it can be enabled again.",
		"remove":  "Delete this extension's files and its setting. Recreating it needs a new code review.",
	}
	review := ExtensionSetupReview{Setting: "extension_setup", Action: value.Action, ID: value.ID, Effect: effects[value.Action]}
	return workrun.AppMutation{Review: true, Summary: "Extension " + value.Action + "d: " + value.ID, Preview: review, Apply: func(ctx context.Context) (any, error) {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if value.Action == "remove" {
			if err := store.Remove(value.ID); err != nil {
				return nil, err
			}
		}
		err := c.settings.Update(func(settings *config.Settings) error {
			if value.Action == "remove" {
				settings.Extensions = removeExtensionSetting(settings.Extensions, value.ID)
			} else {
				settings.Extensions = setExtensionSetting(settings.Extensions, value.ID, value.Action == "enable")
			}
			return nil
		})
		if err != nil {
			return nil, err
		}
		return map[string]any{"id": value.ID, "action": value.Action, "note": "Takes effect from the next chat turn."}, nil
	}}, nil
}

func (c hotCrossBunsAppController) prepareExtensionCreate(ctx context.Context, store extension.Store, value chatExtensionChange) (workrun.AppMutation, error) {
	if strings.TrimSpace(value.Name) == "" {
		return workrun.AppMutation{}, errors.New("a new extension needs a name")
	}
	if strings.TrimSpace(value.Instructions) == "" && len(value.Tools) == 0 {
		return workrun.AppMutation{}, errors.New("a new extension needs instructions, tools or both")
	}
	if len(value.Tools) > 8 {
		return workrun.AppMutation{}, errors.New("a chat-created extension has at most 8 tools")
	}
	draft, err := os.MkdirTemp("", "hcb-extension-draft-")
	if err != nil {
		return workrun.AppMutation{}, err
	}
	defer os.RemoveAll(draft)
	var files []ExtensionFileView
	write := func(path, content string, mode os.FileMode) error {
		target := filepath.Join(draft, filepath.FromSlash(path))
		if err := os.MkdirAll(filepath.Dir(target), 0o700); err != nil {
			return err
		}
		if err := os.WriteFile(target, []byte(content), mode); err != nil {
			return err
		}
		files = append(files, ExtensionFileView{Path: path, Content: content})
		return nil
	}
	manifest := map[string]any{"version": 1, "id": value.ID, "name": value.Name}
	if value.Description != "" {
		manifest["description"] = value.Description
	}
	if strings.TrimSpace(value.Instructions) != "" {
		manifest["prompts"] = []string{"prompts/instructions.md"}
		if err := write("prompts/instructions.md", value.Instructions, 0o600); err != nil {
			return workrun.AppMutation{}, err
		}
	}
	var toolNames []string
	var tools []map[string]any
	for _, tool := range value.Tools {
		interpreter, ok := chatExtensionInterpreters[tool.Language]
		if !ok {
			return workrun.AppMutation{}, fmt.Errorf("tool %q language must be python, node or shell", tool.Name)
		}
		if strings.TrimSpace(tool.Source) == "" {
			return workrun.AppMutation{}, fmt.Errorf("tool %q needs source code", tool.Name)
		}
		source := tool.Source
		if !strings.HasPrefix(source, "#!") {
			source = interpreter.shebang + "\n" + source
		} else if first, _, _ := strings.Cut(source, "\n"); first != interpreter.shebang {
			return workrun.AppMutation{}, fmt.Errorf("tool %q must start with %q or no interpreter line", tool.Name, interpreter.shebang)
		}
		path := "tools/" + tool.Name + interpreter.suffix
		if err := write(path, source, 0o700); err != nil {
			return workrun.AppMutation{}, err
		}
		parameters := tool.Parameters
		if len(parameters) == 0 {
			parameters = json.RawMessage(`{"type":"object","properties":{},"additionalProperties":false}`)
		}
		spec := map[string]any{"name": tool.Name, "description": tool.Description, "parameters": parameters, "command": []string{path}}
		if tool.TimeoutSeconds > 0 {
			spec["timeout_seconds"] = tool.TimeoutSeconds
		}
		tools = append(tools, spec)
		toolNames = append(toolNames, "extension_"+value.ID+"_"+tool.Name)
	}
	if len(tools) > 0 {
		manifest["tools"] = tools
	}
	encoded, err := json.MarshalIndent(manifest, "", "  ")
	if err != nil {
		return workrun.AppMutation{}, err
	}
	if err := write("hot-cross-buns-extension.json", string(encoded)+"\n", 0o600); err != nil {
		return workrun.AppMutation{}, err
	}
	prepared, err := store.PrepareSource(ctx, draft)
	if err != nil {
		return workrun.AppMutation{}, err
	}
	discard := func() { _ = store.DiscardPrepared(prepared.Token) }
	if prepared.AlreadyInstalled && !value.Replace {
		discard()
		return workrun.AppMutation{}, fmt.Errorf("extension %q is already installed; ask the user before replacing it and set replace", value.ID)
	}
	// Show the manifest first, then instructions and tools in written order.
	files = append(files[len(files)-1:], files[:len(files)-1]...)
	review := ExtensionSetupReview{Setting: "extension_setup", Action: "create", ID: prepared.ID, Name: prepared.Name, Description: prepared.Description, Hash: prepared.Hash, Replaces: prepared.AlreadyInstalled, Tools: toolNames, Files: files,
		Effect: "Install these exact files and enable the extension for future chats. Its instructions join the assistant's guidance. Each tool call asks for review and runs sandboxed without network access or file writes."}
	return workrun.AppMutation{Review: true, Summary: "Extension installed and enabled: " + prepared.ID, Preview: review, Discard: discard, Apply: func(ctx context.Context) (any, error) {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		installed, err := store.CommitPrepared(prepared.Token, prepared.Hash, value.Replace)
		if err != nil {
			return nil, err
		}
		if err := c.settings.Update(func(settings *config.Settings) error {
			settings.Extensions = setExtensionSetting(settings.Extensions, installed.Manifest.ID, true)
			return nil
		}); err != nil {
			return nil, err
		}
		return map[string]any{"id": installed.Manifest.ID, "bundle_sha256": installed.Hash, "tools": toolNames, "note": "Installed and enabled. Its tools are available from the next chat turn; each call asks for review."}, nil
	}}, nil
}

// chatExtensions loads the user's enabled extensions for one foreground chat
// run: instructions for the system prompt and a tool factory for the run's
// source root. A broken extension never blocks chat.
func chatExtensions(settings config.Settings) (string, func(workspace.Root) []workrun.ExtensionTool) {
	resolver, err := extension.DefaultResolver(settings)
	if err != nil {
		return "", nil
	}
	set, err := resolver.LoadInstalled()
	if err != nil || set.Empty() {
		return "", nil
	}
	instructions, err := set.Instructions()
	if err != nil {
		instructions = ""
	}
	return instructions, func(root workspace.Root) []workrun.ExtensionTool {
		// Per-call review happens in workrun before the sidecar starts.
		policy := extension.ToolPolicy{Sandbox: sandbox.DefaultPolicy(), Approve: func(context.Context, string, string) error { return nil }}
		var result []workrun.ExtensionTool
		for _, owned := range set.OwnedTools(root, policy) {
			result = append(result, workrun.ExtensionTool{Extension: owned.Extension, Tool: owned.Tool})
		}
		return result
	}
}
