package workrun

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/gongahkia/hot-cross-buns/internal/agent"
	"github.com/gongahkia/hot-cross-buns/internal/workspace"
)

type countingTool struct{ calls *int }

func (t countingTool) Definition() agent.ToolDefinition {
	return agent.ToolDefinition{Name: "extension_demo_echo"}
}
func (t countingTool) Execute(context.Context, json.RawMessage) (agent.ToolResult, error) {
	*t.calls++
	return agent.ToolResult{Content: "ran"}, nil
}

func TestExtensionToolsRunOnlyAfterPerCallReviewInForegroundChat(t *testing.T) {
	calls := 0
	factory := func(workspace.Root) []ExtensionTool {
		return []ExtensionTool{{Extension: "demo", Tool: countingTool{&calls}}}
	}
	if tools := extensionTools(Request{ExtensionTools: factory}, workspace.Root{}); len(tools) != 0 {
		t.Fatal("background runs exposed extension tools")
	}
	var reviewed []any
	approve := false
	request := Request{ForegroundApp: true, ExtensionTools: factory, ApproveAppChange: func(_ context.Context, preview any) (bool, error) {
		reviewed = append(reviewed, preview)
		return approve, nil
	}}
	tools := extensionTools(request, workspace.Root{})
	if len(tools) != 1 || tools[0].Definition().Name != "extension_demo_echo" {
		t.Fatalf("tools=%v", tools)
	}
	result, err := tools[0].Execute(context.Background(), json.RawMessage(`{"x":1}`))
	if err != nil || calls != 0 || result.Content == "ran" {
		t.Fatalf("declined call ran: %+v %v calls=%d", result, err, calls)
	}
	approve = true
	if result, err = tools[0].Execute(context.Background(), json.RawMessage(`{"x":2}`)); err != nil || calls != 1 || result.Content != "ran" {
		t.Fatalf("approved call: %+v %v calls=%d", result, err, calls)
	}
	review, ok := reviewed[1].(ExtensionReview)
	if len(reviewed) != 2 || !ok || review.Kind != "extension_call" || review.Extension != "demo" || string(review.Arguments) != `{"x":2}` {
		t.Fatalf("review=%+v", reviewed)
	}
	if _, err := extensionTools(Request{ForegroundApp: true, ExtensionTools: factory}, workspace.Root{})[0].Execute(context.Background(), json.RawMessage(`{}`)); err == nil || calls != 1 {
		t.Fatal("ran without a review channel")
	}
}

func TestEnabledExtensionToolsStartListed(t *testing.T) {
	calls := 0
	request := Request{ForegroundApp: true, ExtensionTools: func(workspace.Root) []ExtensionTool {
		return []ExtensionTool{{Extension: "demo", Tool: countingTool{&calls}}}
	}}
	surface := extensionTools(request, workspace.Root{})
	surface[0] = withActivityIcon(surface[0], false)
	if names := initialWorkTools(surface, false); len(names) != 1 || names[0] != "extension_demo_echo" {
		t.Fatalf("initial=%v", names)
	}
	if names := initialWorkTools(surface, true); len(names) != 0 {
		t.Fatalf("compact context listed extension tools: %v", names)
	}
}
