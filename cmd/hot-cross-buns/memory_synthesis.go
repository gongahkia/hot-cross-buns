package main

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/gongahkia/hot-cross-buns/internal/agent"
	"github.com/gongahkia/hot-cross-buns/internal/config"
	"github.com/gongahkia/hot-cross-buns/internal/memorysynthesis"
	"github.com/gongahkia/hot-cross-buns/internal/state"
	sharedusage "github.com/gongahkia/hot-cross-buns/internal/usage"
)

func synthesisIdentity(settings config.Settings) string {
	data, _ := json.Marshal(struct {
		Mode              string
		InferenceMode     string
		History, Learning bool
		Defaults          config.Defaults
		Windows           map[string]int
		Endpoints         map[string]string
		Options           map[string]map[string]string
		Custom            []config.CustomProvider
	}{settings.Desktop.SynthesisMode(), settings.InferenceMode, settings.Desktop.RefersToChats(), settings.Desktop.LearnsFromChats(), settings.Defaults, settings.ContextWindows, settings.ProviderEndpoints, settings.ProviderOptions, settings.CustomProviders})
	return fmt.Sprintf("%x", sha256.Sum256(data))
}
func runDueMemorySynthesis(ctx context.Context, stateDir string, now time.Time) error {
	settings, e := loadSettings()
	if e != nil {
		return e
	}
	if settings.Desktop.SynthesisMode() == "off" {
		return nil
	}
	release, e := state.Guard(stateDir, false)
	if e != nil {
		return e
	}
	defer release()
	store, e := memorysynthesis.Open(stateDir)
	if e != nil {
		return e
	}
	identity := synthesisIdentity(settings)
	bounded, cancel := context.WithTimeout(ctx, 90*time.Second)
	defer cancel()
	check := func(ctx context.Context) error {
		if e := ctx.Err(); e != nil {
			return e
		}
		current, e := loadSettings()
		if e != nil {
			return e
		}
		if synthesisIdentity(current) != identity {
			return errors.New("memory synthesis settings or privacy changed")
		}
		return nil
	}
	// A settings change interrupts inference, and publication rechecks it again.
	go func() {
		ticker := time.NewTicker(time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-bounded.Done():
				return
			case <-ticker.C:
				if check(bounded) != nil {
					cancel()
					return
				}
			}
		}
	}()
	modelContext := sharedusage.WithState(sharedusage.WithCategory(bounded, "memory_synthesis"), stateDir)
	_, e = store.Run(modelContext, memorysynthesis.Options{Mode: settings.Desktop.SynthesisMode(), IncludeHistory: settings.Desktop.RefersToChats() && settings.Desktop.LearnsFromChats(), Now: now, Check: check, Model: func() (agent.Model, error) {
		if settings.Defaults.Provider == "" || settings.Defaults.Model == "" {
			return nil, errors.New("select a chat model before memory synthesis can run")
		}
		return nativeWorkModel(settings.Defaults.Provider, settings.Defaults.Model, "")
	}})
	return e
}
func memorySynthesisLoop(ctx context.Context, stateDir string) {
	ticker := time.NewTicker(time.Minute)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case now := <-ticker.C:
			_ = runDueMemorySynthesis(ctx, stateDir, now)
		}
	}
}
