package workrun

import (
	"context"
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"github.com/gongahkia/hot-cross-buns/internal/action"
	"github.com/gongahkia/hot-cross-buns/internal/agent"
)

type sizedTool struct{ name, description string }

func (t sizedTool) Definition() agent.ToolDefinition {
	return agent.ToolDefinition{Name: t.name, Description: t.description, Parameters: json.RawMessage(`{"type":"object"}`)}
}
func (sizedTool) Execute(context.Context, json.RawMessage) (agent.ToolResult, error) {
	return agent.ToolResult{}, nil
}

// A tool the task needs may use the larger-window headroom; an optional tool
// of the same size still has to fit the stricter startup reserve.
func TestCompactStartupKeepsRequiredToolsBeyondOptionalReserve(t *testing.T) {
	policy := agent.ContextPolicy{Window: 16384}
	request := Request{Mode: action.Draft, Objective: "Summarise totals.csv."}
	limit := policy.InputLimit()
	startup := limit - max(2560, limit/4)
	ceiling := limit - limit/8
	base, _ := workBootstrap(request, nil, []agent.Tool{sizedTool{"inspect_table", "x"}}, policy, true, "")
	baseTokens := policy.RequestTokens(agent.TurnRequest{System: base})
	size := startup + (ceiling-startup)/2 - baseTokens
	if size <= 0 {
		t.Fatalf("compact system prompt alone (%d) leaves no room between %d and %d", baseTokens, startup, ceiling)
	}
	large := strings.Repeat("a", size)
	surface := []agent.Tool{sizedTool{"inspect_table", large}, sizedTool{"list_files", large}}
	_, names := workBootstrap(request, nil, surface, policy, true, "")
	if !slices.Contains(names, "inspect_table") {
		t.Fatalf("required table tool was dropped: %v", names)
	}
	if slices.Contains(names, "list_files") {
		t.Fatalf("optional tool ignored the startup reserve: %v", names)
	}
}
