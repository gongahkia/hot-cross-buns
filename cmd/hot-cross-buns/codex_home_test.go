package main

import (
	"os"
	"strings"
	"testing"
)

// TestMain keeps unit tests from discovering the developer's own signed-in
// Codex CLI and Pi. Opt-in live tests set CODEX_HOME or their own switches.
func TestMain(m *testing.M) {
	live := false
	for _, entry := range os.Environ() {
		live = live || strings.HasPrefix(entry, "HOT_CROSS_BUNS_LIVE_") || strings.HasPrefix(entry, "HCB_RUN_LIVE_")
	}
	if !live && os.Getenv("HOT_CROSS_BUNS_PI") == "" {
		os.Setenv("HOT_CROSS_BUNS_PI", "off")
	}
	if !live && os.Getenv("HOT_CROSS_BUNS_ACP") == "" {
		os.Setenv("HOT_CROSS_BUNS_ACP", "off")
	}
	if os.Getenv("CODEX_HOME") == "" && !live {
		dir, err := os.MkdirTemp("", "hcb-test-codex-home-")
		if err != nil {
			panic(err)
		}
		os.Setenv("CODEX_HOME", dir)
		code := m.Run()
		os.RemoveAll(dir)
		os.Exit(code)
	}
	os.Exit(m.Run())
}
