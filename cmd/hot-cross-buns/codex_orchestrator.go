package main

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/gongahkia/hot-cross-buns/internal/agent"
	"github.com/gongahkia/hot-cross-buns/internal/cliagent"
	"github.com/gongahkia/hot-cross-buns/internal/config"
)

const codexOrchestrator = cliagent.CodexModelProvider

func codexOrchestratorModel() string {
	return strings.TrimSpace(os.Getenv("HOT_CROSS_BUNS_CODEX_ORCHESTRATOR_MODEL"))
}

func configuredCodexOrchestrator(name string) (cliagent.CodexModel, error) {
	if codexOrchestratorModel() == "" || name != codexOrchestratorModel() {
		return cliagent.CodexModel{}, errors.New("enable the experimental Codex CLI orchestrator with HOT_CROSS_BUNS_CODEX_ORCHESTRATOR_MODEL")
	}
	if runtime.GOOS != "darwin" && runtime.GOOS != "linux" {
		return cliagent.CodexModel{}, errors.New("the Codex orchestrator requires macOS or Linux CLI isolation")
	}
	path, err := exec.LookPath("codex")
	if err != nil {
		return cliagent.CodexModel{}, errors.New("install Codex CLI and put it on Hot Cross Buns's PATH")
	}
	path, err = filepath.EvalSymlinks(path)
	if err != nil {
		return cliagent.CodexModel{}, errors.New("the installed Codex CLI could not be located")
	}
	home := os.Getenv("CODEX_HOME")
	if home == "" {
		userHome, err := os.UserHomeDir()
		if err != nil {
			return cliagent.CodexModel{}, errors.New("the local Codex home could not be located")
		}
		home = filepath.Join(userHome, ".codex")
	}
	effort := os.Getenv("HOT_CROSS_BUNS_CODEX_ORCHESTRATOR_EFFORT")
	switch effort {
	case "", "low", "medium", "high", "xhigh", "max", "ultra":
	default:
		return cliagent.CodexModel{}, errors.New("invalid Codex orchestrator reasoning effort")
	}
	return cliagent.CodexModel{Effort: effort, Config: cliagent.Config{
		Kind: "codex", AuthMode: "codex_login", CodexHome: home, Executable: path,
		Model: name, TimeoutSeconds: 150,
	}}, nil
}

func codexOrchestratorIssue(settings config.Settings, name string) error {
	if settings.LocalOnly() {
		return errLocalInference
	}
	engine, err := configuredCodexOrchestrator(name)
	if err != nil {
		return err
	}
	return engine.CheckLogin()
}

type cloudCodexModel struct{ cliagent.CodexModel }

func (m cloudCodexModel) Complete(ctx context.Context, request agent.TurnRequest) (agent.Turn, error) {
	if err := checkCloudInference(); err != nil {
		return agent.Turn{}, err
	}
	return m.CodexModel.Complete(ctx, request)
}
