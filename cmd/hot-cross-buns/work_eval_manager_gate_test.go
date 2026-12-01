package main

import (
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gongahkia/hot-cross-buns/internal/config"
	"github.com/gongahkia/hot-cross-buns/internal/eval"
)

func TestManagerGateRejectsCloudDefaultsAndRetainsBlocker(t *testing.T) {
	t.Setenv("HOT_CROSS_BUNS_CONFIG_DIR", t.TempDir())
	settings, err := config.DefaultStore()
	if err != nil {
		t.Fatal(err)
	}
	profile := config.Default()
	profile.InferenceMode = ""
	profile.Defaults = config.Defaults{Provider: "openai", Model: "gpt-5.6"}
	if err := settings.Save(profile); err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(t.TempDir(), "report")
	args := []string{"manager-gate", "--report-dir", dir}
	if err := workEvalCommand(args, io.Discard); err == nil || !strings.Contains(err.Error(), "configured local model") {
		t.Fatalf("hosted inference was not rejected: %v", err)
	}
	data, err := os.ReadFile(filepath.Join(dir, "qualification.json"))
	if err != nil {
		t.Fatal(err)
	}
	var result eval.ManagerGateResult
	if json.Unmarshal(data, &result) != nil || result.Status != "blocked" || result.ObservedTrials != 0 || result.SetupIssue == "" || result.Provider != "openai" {
		t.Fatalf("missing blocked qualification: %+v", result)
	}
	if err := workEvalCommand(args, io.Discard); err == nil || !strings.Contains(err.Error(), "create new manager gate report directory") {
		t.Fatalf("overwriting a prior report was not rejected: %v", err)
	}
	saved, err := settings.Load()
	if err != nil || saved.Defaults != profile.Defaults || saved.LocalOnly() {
		t.Fatalf("qualification changed the user's saved profile: %v, %+v", err, saved.Defaults)
	}
}

func TestManagerGateDoesNotAcceptPartialSuitesOrUnsafeEndpoints(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "report")
	for _, flag := range []string{"--attempts=1", "--case=simple-project-lookup", "--provider=local"} {
		if err := workEvalCommand([]string{"manager-gate", "--report-dir", dir, flag}, io.Discard); err == nil || !strings.Contains(err.Error(), "usage:") {
			t.Fatalf("unexpected acceptance of %s: %v", flag, err)
		}
	}
	if _, err := os.Stat(dir); !os.IsNotExist(err) {
		t.Fatalf("invalid invocation wrote a report: %v", err)
	}
	for _, provider := range []config.CustomProvider{
		{ID: "private", BaseURL: "http://192.168.0.1:12401/v1/chat/completions", SelfHosted: true, Models: []string{"manager"}},
		{ID: "keyed", BaseURL: "http://127.0.0.1:12401/v1/chat/completions", APIKeyEnv: "FIXTURE_GATE_KEY", Models: []string{"manager"}},
	} {
		settings := config.Default()
		settings.CustomProviders = []config.CustomProvider{provider}
		if _, err := managerGateBackend(settings, config.Defaults{Provider: provider.ID, Model: "manager"}); err == nil {
			t.Fatalf("accepted unsupported endpoint %s", provider.ID)
		}
	}
}
