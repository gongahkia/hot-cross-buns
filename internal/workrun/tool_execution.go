package workrun

import (
	"encoding/json"
	"path"
	"slices"
	"strings"

	"github.com/gongahkia/hot-cross-buns/internal/agent"
	"github.com/gongahkia/hot-cross-buns/internal/tools"
)

const compactWorkInputLimit = 32768

func workBootstrap(request Request, initial []agent.Message, surface []agent.Tool, policy agent.ContextPolicy, deferred bool, knowledge string) (string, []string) {
	limit := policy.InputLimit()
	if limit > compactWorkInputLimit {
		var names []string
		if deferred && request.reviewedPlan == nil && len(surface) > 24 {
			names = initialWorkTools(surface, false)
		}
		turn := agent.TurnRequest{System: systemPrompt(request, false) + knowledge, Messages: initial}
		for _, tool := range surface {
			definition := tool.Definition()
			if names == nil || slices.Contains(names, definition.Name) {
				turn.Tools = append(turn.Tools, definition)
			}
		}
		// Keep room for discovery and a bounded evidence result on the next turn.
		if policy.RequestTokens(turn) <= limit-limit/8 {
			return turn.System, names
		}
	}
	var names []string
	if deferred {
		names = initialWorkTools(surface, true)
		objective := strings.ToLower(request.Objective)
		for _, tool := range surface {
			name := tool.Definition().Name
			switch name {
			case "extract_document":
				if strings.Contains(objective, ".pdf") {
					names = append(names, name)
				}
			case "reconcile_tables":
				if request.catalog != nil {
					if _, matched := parseReconciliationDraft(request, request.catalog); matched {
						names = append(names, name)
					}
				}
			case "work_write_document":
				for _, output := range request.Contract.Artifacts {
					if ext := strings.ToLower(path.Ext(output.Path)); ext == ".docx" || ext == ".pdf" {
						names = append(names, name)
						break
					}
				}
			}
		}
	}
	return systemPrompt(request, true) + knowledge, names
}

func initialWorkTools(surface []agent.Tool, compact bool) []string {
	// Common conversational, observation and handoff tools stay immediately
	// available. Large provider/document/app surfaces are found on demand.
	initial := "read_file list_files search_files read_evidence write_artifact artifact_status"
	if !compact {
		initial += " filesystem knowledge_search knowledge_read memory_remember memory_enrich_project web_access http_fetch search_web list_agents start_agent delegate_agents inspect_agent await_agent cancel_agent steer_agent answer_agent check_claims hot_cross_buns_request_access hot_cross_buns_app_inspect hot_cross_buns_app_update"
	}
	common := map[string]bool{}
	for _, name := range strings.Fields(initial) {
		common[name] = true
	}
	names := []string{}
	for _, tool := range surface {
		if name := tool.Definition().Name; common[name] {
			names = append(names, name)
		}
	}
	return names
}
func frozenIndependentRead(surface []agent.Tool) func(agent.ToolCall) bool {
	safe := map[string]bool{}
	for _, tool := range surface {
		if decorated, ok := tool.(activityIconTool); ok {
			tool = decorated.Tool
		}
		switch tool.(type) {
		case tools.ReadFile, tools.ListFiles, tools.SearchFiles:
			safe[tool.Definition().Name] = true
		}
	}
	return func(call agent.ToolCall) bool {
		if !safe[call.Name] {
			return false
		}
		var input struct {
			Path string `json:"path"`
		}
		if json.Unmarshal(call.Arguments, &input) != nil || strings.Contains(input.Path, "\\") {
			return false
		}
		cleaned := path.Clean(input.Path)
		return cleaned == "source" || strings.HasPrefix(cleaned, "source/")
	}
}
