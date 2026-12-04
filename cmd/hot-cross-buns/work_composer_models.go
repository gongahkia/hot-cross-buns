package main

import (
	"os"
	"strings"
	"time"

	"github.com/gongahkia/hot-cross-buns/internal/auth"
	"github.com/gongahkia/hot-cross-buns/internal/config"
	"github.com/gongahkia/hot-cross-buns/internal/model"
	"github.com/gongahkia/hot-cross-buns/internal/workapp"
)

// Read only Hot Cross Buns's configured providers. Discovery, credentials and downloads
// stay in model management; opening the composer never starts network activity.
func workComposerModels(store config.Store, stateDir string) ([]workapp.ComposerModel, error) {
	settings, err := store.Load()
	if err != nil {
		return nil, err
	}
	credentials, err := auth.New(stateDir)
	if err != nil {
		return nil, err
	}
	choices := []workapp.ComposerModel{}
	add := func(provider, name string) {
		for _, choice := range choices {
			if choice.Provider == provider && choice.Model == name {
				return
			}
		}
		label := strings.TrimSpace(settings.ModelAliases[config.ModelAliasKey(provider, name)])
		if label == "" {
			label = name
		}
		choices = append(choices, workapp.ComposerModel{Provider: provider, Model: name, Label: label})
	}
	for _, id := range model.Names() {
		if settings.LocalOnly() {
			break
		}
		provider, err := model.ParseProvider(id)
		if err != nil {
			continue
		}
		ready := len(remainingCredentialSources(provider)) > 0
		credential, found, readErr := credentials.Read(hotCrossBunsCredentialStoreKey(provider))
		if readErr != nil {
			ready = false
		} else if found {
			ready = credential.IsAPIKey() && !credential.Expired(time.Now())
		}
		if !ready {
			continue
		}
		for _, name := range model.CuratedModels(provider) {
			add(id, name)
		}
		for _, name := range settings.OrchestratorModels[id] {
			add(id, name)
		}
		if id == settings.Defaults.Provider {
			add(id, model.EffectiveModel(provider, settings.Defaults.Model))
		}
	}
	if name := codexOrchestratorModel(); name != "" && !settings.LocalOnly() {
		add(codexOrchestrator, name)
	}
	for _, provider := range settings.CustomProviders {
		if settings.LocalOnly() && !localInferenceEndpoint(provider, provider.BaseURL) {
			continue
		}
		if provider.APIKeyEnv != "" && strings.TrimSpace(os.Getenv(provider.APIKeyEnv)) == "" {
			continue
		}
		for _, name := range provider.Models {
			add(provider.ID, name)
		}
	}
	for i := range choices {
		selected := settings
		selected.Defaults = config.Defaults{Provider: choices[i].Provider, Model: choices[i].Model}
		status, err := workModelStatusForSettings(selected, stateDir)
		choices[i].Processing = status.Processing.Kind
		if choices[i].Provider == codexOrchestrator && status.Issue != "" {
			choices[i].Unavailable = status.Issue
			continue
		}
		if err != nil || status.Issue != "" {
			choices[i].Unavailable = "Complete this provider's model, credentials and endpoint setup before using it."
		}
	}
	return choices, nil
}
