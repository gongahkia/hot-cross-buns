package cliagent

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"
)

// HCB_RUN_LIVE_CODEX_MODELS=1 go test ./internal/cliagent -run TestLiveCodexListModels -v
func TestLiveCodexListModels(t *testing.T) {
	if os.Getenv("HCB_RUN_LIVE_CODEX_MODELS") != "1" {
		t.Skip("opt-in signed-in Codex model catalogue")
	}
	path, err := exec.LookPath("codex")
	if err != nil {
		t.Fatal(err)
	}
	path, _ = filepath.EvalSymlinks(path)
	home, _ := os.UserHomeDir()
	engine := CodexModel{Config: Config{Kind: "codex", AuthMode: "codex_login", CodexHome: filepath.Join(home, ".codex"), Executable: path, TimeoutSeconds: 60}}
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	models, err := engine.ListModels(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defaults := 0
	for _, model := range models {
		t.Log(model.ID, model.DisplayName, model.Default)
		if model.Default {
			defaults++
		}
	}
	if defaults != 1 {
		t.Fatal("expected one default model", defaults)
	}
}
