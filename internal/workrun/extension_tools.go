package workrun

import (
	"context"
	"encoding/json"
	"errors"

	"github.com/gongahkia/hot-cross-buns/internal/agent"
	"github.com/gongahkia/hot-cross-buns/internal/workspace"
)

// ExtensionReview is the host-built preview for one extension tool call.
type ExtensionReview struct {
	Kind      string          `json:"kind"`
	Extension string          `json:"extension"`
	Tool      string          `json:"tool"`
	Arguments json.RawMessage `json:"arguments"`
	Effect    string          `json:"effect"`
}

// reviewedExtensionTool asks the foreground user before every call of a
// user-installed extension tool. The sidecar itself runs sandboxed.
type reviewedExtensionTool struct {
	inner     agent.Tool
	extension string
	request   Request
}

func (t reviewedExtensionTool) Definition() agent.ToolDefinition { return t.inner.Definition() }

func (t reviewedExtensionTool) Execute(ctx context.Context, arguments json.RawMessage) (agent.ToolResult, error) {
	if t.request.ApproveAppChange == nil {
		return agent.ToolResult{}, errors.New("extension tools need review in the foreground Hot Cross Buns app")
	}
	if !json.Valid(arguments) {
		return agent.ToolResult{}, errors.New("extension tool arguments must be valid JSON")
	}
	approved, err := t.request.ApproveAppChange(ctx, ExtensionReview{
		Kind: "extension_call", Extension: t.extension, Tool: t.inner.Definition().Name, Arguments: arguments,
		Effect: "Run this installed extension tool once, sandboxed without network access and without write access to your files.",
	})
	if err != nil {
		return agent.ToolResult{}, err
	}
	if !approved {
		return agent.ToolResult{Content: "The user declined this extension tool call. Do not retry it without a fresh request."}, nil
	}
	return t.inner.Execute(ctx, arguments)
}

// extensionTools exposes enabled extensions in foreground chat only, each
// behind a per-call review.
func extensionTools(request Request, root workspace.Root) []agent.Tool {
	if !request.ForegroundApp || request.ExtensionTools == nil {
		return nil
	}
	var result []agent.Tool
	for _, tool := range request.ExtensionTools(root) {
		result = append(result, reviewedExtensionTool{inner: tool.Tool, extension: tool.Extension, request: request})
	}
	return result
}

// ExtensionTool is one sidecar tool with the extension that declares it.
type ExtensionTool struct {
	Extension string
	Tool      agent.Tool
}
