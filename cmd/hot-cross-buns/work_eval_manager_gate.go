package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"

	"github.com/gongahkia/hot-cross-buns/internal/agent"
	"github.com/gongahkia/hot-cross-buns/internal/codeexec"
	"github.com/gongahkia/hot-cross-buns/internal/config"
	"github.com/gongahkia/hot-cross-buns/internal/eval"
	"github.com/gongahkia/hot-cross-buns/internal/localmodel"
	"github.com/gongahkia/hot-cross-buns/internal/sandbox"
	"github.com/gongahkia/hot-cross-buns/internal/workrun"
)

func workManagerGateCommand(args []string, out io.Writer) error {
	flags := flag.NewFlagSet("manager-gate", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	providerID := flags.String("provider", "", "configured local provider override")
	modelName := flags.String("model", "", "configured model override")
	directory := flags.String("report-dir", "", "new private report directory")
	if err := flags.Parse(args); err != nil || flags.NArg() > 0 || *directory == "" || (*providerID == "") != (*modelName == "") {
		return errors.New("usage: work eval manager-gate --report-dir NEW_DIR [--provider LOCAL_PROVIDER --model MODEL]")
	}
	settings, err := loadSettings()
	if err != nil {
		return err
	}
	selected := settings.Defaults
	if *providerID != "" {
		selected = config.Defaults{Provider: *providerID, Model: *modelName}
	}
	if provider, found := configuredCustomProvider(settings, selected.Provider); found {
		selected.Provider = provider.ID
		if selected.Model == "" {
			selected.Model = provider.DefaultModel
		}
	}
	root, err := filepath.Abs(*directory)
	if err != nil {
		return err
	}
	if err := os.Mkdir(root, 0700); err != nil {
		return fmt.Errorf("create new manager gate report directory: %w", err)
	}
	path, dataset, err := eval.PrepareManagerGateCorpus(filepath.Join(root, "fixture"))
	if err != nil {
		return err
	}
	options := eval.WorkEvalOptions{
		ID: "local-manager", Harness: commit, Provider: selected.Provider, Model: selected.Model,
		ReportDir: filepath.Join(root, "work"), Attempts: eval.ManagerGateAttempts, Split: eval.WorkSplitAll,
		Delegation: true, Live: true, CLIWorkers: "fixtures", CLIRoles: []string{"cli_codex", "cli_opencode"},
	}
	var caseSeconds int
	for _, c := range dataset.Cases {
		options.MaxRequests += c.Limits.ModelRequests * options.Attempts
		caseSeconds += c.Limits.WallSeconds * options.Attempts
	}
	report := eval.WorkExperiment{Provider: selected.Provider, Model: selected.Model, Harness: commit}
	var profile *agent.ContextPolicy
	backend, setupErr := managerGateBackend(settings, selected)
	var runErr error
	if setupErr == nil {
		contextPolicy := agent.ContextFor(backend)
		profile = &contextPolicy
		restore, fixtureErr := activateEvalCLIFixtures()
		setupErr = fixtureErr
		if setupErr == nil {
			defer restore()
			signals, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
			defer stop()
			ctx, cancel := context.WithTimeout(signals, time.Duration(caseSeconds+60)*time.Second)
			defer cancel()
			report, runErr = eval.RunWorkExperiment(ctx, path, dataset, options, func(_ eval.WorkCase, state string) (workrun.Service, error) {
				workers, err := fixtureEvalCLIWorkers(state)
				if err != nil {
					return workrun.Service{}, err
				}
				return workrun.Service{
					Executor: workrun.Executor{Model: backend, StateDir: state, DeferredTools: true, DisableGuidedDrafts: true,
						Code: backend.codeDelegate(state), CodeSession: backend.codeSession(state)},
					Defaults: &workrun.Request{Provider: selected.Provider + "/" + selected.Model, ExternalAgents: workers},
				}, nil
			})
		}
	}
	result := eval.ScoreManagerGate(dataset, report)
	result.Provider, result.Model, result.Harness = selected.Provider, selected.Model, commit
	result.Context = profile
	if err := errors.Join(setupErr, runErr); err != nil {
		result.SetupIssue = err.Error()
		if result.Status == "qualified" {
			result.Status = "not_qualified"
		}
	}
	if err := eval.WriteManagerGateResult(root, result); err != nil {
		return err
	}
	if _, err := fmt.Fprintf(out, "Local manager %s/%s: %s, %d/%d verified trials. %s\n", selected.Provider, selected.Model,
		result.Status, result.VerifiedTrials, result.RequiredTrials, filepath.Join(root, "qualification.json")); err != nil {
		return err
	}
	if err := errors.Join(setupErr, runErr); err != nil {
		return err
	}
	if result.Status != "qualified" {
		return errors.New("local manager did not pass qualification")
	}
	return nil
}

func managerGateBackend(settings config.Settings, selected config.Defaults) (*nativeWorkBackend, error) {
	provider, found := configuredCustomProvider(settings, selected.Provider)
	if !found || provider.APIKeyEnv != "" || !customProviderSupportsModel(provider, selected.Model) {
		return nil, errors.New("qualification requires a configured local model without a provider API key")
	}
	if _, err := localmodel.LocalURL(provider.BaseURL); err != nil {
		return nil, fmt.Errorf("qualification requires a loopback inference endpoint: %w", err)
	}
	if _, err := sandbox.StrictAvailability(); err != nil {
		return nil, fmt.Errorf("qualification requires the existing worker sandbox: %w", err)
	}
	settings.InferenceMode = "local_only"
	model, err := newCustomModelBackend(settings, provider, selected.Model, "")
	if err != nil {
		return nil, err
	}
	profile, err := configuredModelContext(settings, provider.ID, selected.Model)
	if err != nil {
		return nil, err
	}
	model = agent.WithContextPolicy(model, profile)
	return &nativeWorkBackend{Model: model, code: codeexec.Executor{Model: model, Sandbox: sandbox.DefaultPolicy()}}, nil
}
