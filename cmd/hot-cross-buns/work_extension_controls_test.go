package main

import (
	"context"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/gongahkia/hot-cross-buns/internal/config"
	"github.com/gongahkia/hot-cross-buns/internal/extension"
	"github.com/gongahkia/hot-cross-buns/internal/extensionaccess"
	"github.com/gongahkia/hot-cross-buns/internal/workapp"
)

func TestExtensionSettingsPageShowsStateAndPinsEveryChangeToTheShownVersion(t *testing.T) {
	data, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("HOT_CROSS_BUNS_DATA_DIR", data)
	t.Setenv("HOT_CROSS_BUNS_CONFIG_DIR", t.TempDir())
	settingsStore, err := config.DefaultStore()
	if err != nil {
		t.Fatal(err)
	}
	c := appControllerForTest(t)
	c.settings = settingsStore
	state := c.stateDir
	install := func(action, text string) {
		t.Helper()
		prepared, err := c.Prepare(context.Background(), extensionChange(t, map[string]any{"action": action, "id": "say-it", "name": "Say it", "description": "Says a word.",
			"instructions": "Use say when asked.", "tools": []map[string]any{{"name": "say", "description": "Say a word.", "language": "shell", "source": "printf '{\"content\":\"" + text + "\"}'\n"}}}))
		if err != nil {
			t.Fatal(err)
		}
		if _, err := prepared.Apply(context.Background()); err != nil {
			t.Fatal(err)
		}
	}
	install("create", "one")
	install("update", "two")
	store, _ := extension.DefaultStore()
	current, _ := installedExtension(store, "say-it")
	previous, _, _ := store.Previous("say-it")
	access, _ := extensionaccess.Open(state)
	tool := extension.ToolName("say-it", "say")
	access.Grant(extensionaccess.Scope{Extension: "say-it", Hash: current.Hash, Tool: tool})
	access.RecordFailure(extensionaccess.Failure{At: time.Now(), Extension: "say-it", Hash: current.Hash, Tool: tool, Error: "extension \"say-it\" tool \"say\" failed\nhint: something"})

	control := func(action string, args ...string) workapp.ControlScreen {
		t.Helper()
		screen, err := extensionControl(context.Background(), state, action, args)
		if err != nil {
			t.Fatal(action, err)
		}
		return screen
	}
	list := control("status")
	if len(list.Actions) != 2 || list.Actions[0].Label != "Say it" || !strings.Contains(list.Actions[0].Detail, "Enabled · 1 tool · 1 always allowed · 1 recent failure") {
		t.Fatalf("%+v", list.Actions)
	}
	detail := control("inspect", "say-it", current.Hash)
	text := panelText(detail)
	for _, want := range []string{"always allowed", "Previous version kept: " + shortHash(previous.Hash), "Recent failures", "hint: something", "Use say when asked."} {
		if !strings.Contains(text, want) {
			t.Fatalf("missing %q in %s", want, text)
		}
	}
	labels := actionLabels(detail)
	for _, want := range []string{"Disable", "Stop always allowing say", "Roll back to previous version", "Clear failure history", "Remove extension"} {
		if !strings.Contains(labels, want) {
			t.Fatalf("missing action %q in %s", want, labels)
		}
	}
	if _, err := extensionControl(context.Background(), state, "disable", []string{"say-it", previous.Hash}); err == nil {
		t.Fatal("acted on a version the user was not shown")
	}
	detail = control("revoke", "say-it", current.Hash, tool)
	if policy, _ := access.Get(); len(policy.Grants) != 0 || !strings.Contains(panelText(detail), "asks before each run") {
		t.Fatal("revoke")
	}
	detail = control("rollback", "say-it", current.Hash, previous.Hash)
	if restored, _ := installedExtension(store, "say-it"); restored.Hash != previous.Hash || !strings.Contains(detail.Panel.Notice, "Rolled back") {
		t.Fatal("rollback")
	}
	control("disable", "say-it", previous.Hash)
	if settings, _ := settingsStore.Load(); extensionEnabled(settings.Extensions)["say-it"] {
		t.Fatal("disable")
	}
	list = control("remove", "say-it", previous.Hash)
	if installed, _ := store.List(); len(installed) != 0 || len(list.Actions) != 1 {
		t.Fatal("remove")
	}
	if failures, _ := access.Failures("say-it"); len(failures) != 0 {
		t.Fatal("remove kept the failure history")
	}
}

func panelText(screen workapp.ControlScreen) string {
	var b strings.Builder
	b.WriteString(screen.Panel.Title + "\n" + screen.Panel.Subtitle + "\n" + screen.Panel.Notice + "\n")
	for _, block := range screen.Panel.Blocks {
		b.WriteString(block.Title + "\n" + strings.Join(block.Lines, "\n") + "\n")
	}
	return b.String()
}

func actionLabels(screen workapp.ControlScreen) string {
	var labels []string
	for _, action := range screen.Actions {
		labels = append(labels, action.Label)
	}
	return strings.Join(labels, " | ")
}
