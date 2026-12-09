package main

import (
	"context"
	"errors"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/gongahkia/hot-cross-buns/internal/agent"
	"github.com/gongahkia/hot-cross-buns/internal/cliagent"
	"github.com/gongahkia/hot-cross-buns/internal/config"
	"github.com/gongahkia/hot-cross-buns/internal/workapp"
)

// acpBrain runs installed agent CLIs that speak the Agent Client Protocol
// (Gemini CLI, OpenCode, Qwen Code, Copilot CLI, Kimi, Mistral Vibe, Goose)
// through HCB's tool loop. Model names are "<agent>" for the agent's own
// default model, or "<agent>/<agent model>".
const acpBrain = cliagent.ACPModelProvider

// acpAgentsOff lets tests and users turn the route off.
func acpAgentsOff() bool {
	return strings.EqualFold(strings.TrimSpace(os.Getenv("HOT_CROSS_BUNS_ACP")), "off")
}

func acpInstalled() []cliagent.ACPAgent {
	if acpAgentsOff() {
		return nil
	}
	var installed []cliagent.ACPAgent
	for _, a := range cliagent.ACPAgents {
		if a.Installed() {
			installed = append(installed, a)
		}
	}
	return installed
}

// acpModelCache holds each agent's model list, filled in the background so
// opening the model picker never waits on an agent.
var acpModelCache struct {
	sync.Mutex
	models  map[string][]string
	checked map[string]time.Time
}

func acpCatalog(a cliagent.ACPAgent) []string {
	acpModelCache.Lock()
	defer acpModelCache.Unlock()
	if acpModelCache.models == nil {
		acpModelCache.models, acpModelCache.checked = map[string][]string{}, map[string]time.Time{}
	}
	if time.Since(acpModelCache.checked[a.ID]) > 10*time.Minute {
		acpModelCache.checked[a.ID] = time.Now()
		go func() {
			ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
			defer cancel()
			models, err := cliagent.ACPModels(ctx, a)
			if err != nil {
				return
			}
			acpModelCache.Lock()
			acpModelCache.models[a.ID] = models
			acpModelCache.Unlock()
		}()
	}
	return acpModelCache.models[a.ID]
}

func acpDefaultModel(config.Settings) string {
	if installed := acpInstalled(); len(installed) > 0 {
		return installed[0].ID
	}
	return ""
}

func acpParse(name string) (cliagent.ACPAgent, string, error) {
	id, model, _ := strings.Cut(strings.TrimSpace(name), "/")
	a, found := cliagent.FindACPAgent(id)
	if !found {
		return cliagent.ACPAgent{}, "", errors.New("choose an ACP agent such as gemini, opencode or qwen")
	}
	if len(model) > 128 || strings.ContainsAny(model, " \t\r\n") {
		return cliagent.ACPAgent{}, "", errors.New("the agent model name is invalid")
	}
	return a, model, nil
}

func acpIssue(settings config.Settings, name string) error {
	if acpAgentsOff() {
		return errors.New("ACP agents are turned off (HOT_CROSS_BUNS_ACP=off)")
	}
	a, _, err := acpParse(name)
	if err != nil {
		return err
	}
	if !a.Installed() {
		return errors.New("install " + a.Name + " and put " + a.Command + " on Hot Cross Buns's PATH")
	}
	if settings.LocalOnly() {
		return errLocalInference
	}
	return nil
}

func acpProcessing(name string) workapp.ModelProcessing {
	a, _, _ := acpParse(name)
	description := "The installed " + a.Name + " sends selected context to its model provider under the login you gave it. "
	switch a.Reasoning {
	case "hidden":
		description += "Reasoning hidden: it did not share its reasoning in testing, so the activity view shows only its answers and tool use."
	case "model":
		description += "Its reasoning appears in the activity view when the chosen model reasons; some models share none."
	default:
		description += "Reasoning not yet checked: the activity view shows any thoughts it shares."
	}
	return workapp.ModelProcessing{Kind: "remote", Destination: a.Name, Description: description}
}

func acpContextPolicy(name string) agent.ContextPolicy {
	// The agent manages its own context window; HCB only bounds what it sends.
	return agent.ContextPolicy{Provider: acpBrain, Model: name, Window: 128000, Encoding: "o200k_base", Source: "ACP agent manages its own context"}.Normalized()
}

func acpModel(settings config.Settings, name string) (agent.Model, error) {
	if err := acpIssue(settings, name); err != nil {
		return nil, err
	}
	a, model, _ := acpParse(name)
	executable, err := os.Executable()
	if err != nil {
		return nil, err
	}
	return cloudACPModel{cliagent.ACPModel{Agent: a, Model: model, Relay: []string{executable, "acp-mcp-relay"}}}, nil
}

type cloudACPModel struct{ cliagent.ACPModel }

func (m cloudACPModel) Complete(ctx context.Context, request agent.TurnRequest) (agent.Turn, error) {
	if err := checkCloudInference(); err != nil {
		return agent.Turn{}, err
	}
	return m.ACPModel.Complete(ctx, request)
}

func (m cloudACPModel) CompleteStream(ctx context.Context, request agent.TurnRequest, onText func(string)) (agent.Turn, error) {
	if err := checkCloudInference(); err != nil {
		return agent.Turn{}, err
	}
	return m.ACPModel.CompleteStream(ctx, request, onText)
}
