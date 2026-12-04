package cliagent

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"testing"

	"github.com/gongahkia/hot-cross-buns/internal/agent"
)

func TestCodexToolSchemaTracksDiscoveredTools(t *testing.T) {
	for _, names := range [][]string{{"discover_tools", "read_file"}, {"discover_tools", "read_file", "filesystem"}} {
		var tools []agent.ToolDefinition
		for _, name := range names {
			tools = append(tools, agent.ToolDefinition{Name: name})
		}
		type schema struct {
			Properties map[string]*schema
			Items      *schema
			Enum       []string
		}
		var response schema
		if err := json.Unmarshal(codexToolSchema(tools, false), &response); err != nil {
			t.Fatal(err)
		}
		if got := response.Properties["calls"].Items.Properties["name"].Enum; !slices.Equal(got, names) {
			t.Fatalf("tool enum = %v, want %v", got, names)
		}
	}
}

func TestCodexTurnOnlyReturnsScopedToolRequests(t *testing.T) {
	catalog := []agent.ToolDefinition{{Name: "read_fixture"}}
	valid := agent.Turn{Text: `{"text":"","calls":[{"name":"read_fixture","arguments_json":"{\"path\":\"notes.txt\"}"}]}`}
	turn, err := decodeCodexToolResponse(valid, catalog)
	if err != nil || len(turn.ToolCalls) != 1 || turn.ToolCalls[0].ID == "" || turn.ToolCalls[0].Name != "read_fixture" ||
		string(turn.ToolCalls[0].Arguments) != `{"path":"notes.txt"}` {
		t.Fatalf("turn=%+v err=%v", turn, err)
	}
	for _, reply := range []string{
		`{"text":"","calls":[{"name":"shell","arguments_json":"{}"}]}`,
		`{"text":"","calls":[{"name":"read_fixture","arguments_json":"[]"}]}`,
		`{"text":"","calls":null}`,
	} {
		if turn, err := decodeCodexToolResponse(agent.Turn{Text: reply}, catalog); err == nil || len(turn.ToolCalls) != 0 {
			t.Fatalf("accepted invalid output %s: %+v %v", reply, turn, err)
		}
	}
}

func TestCodexEmptyToolTurnReportsRecoverableEmptyOutput(t *testing.T) {
	_, err := decodeCodexToolResponse(agent.Turn{Text: `{"text":"","calls":[]}`}, []agent.ToolDefinition{{Name: "filesystem"}})
	var empty agent.EmptyModelOutput
	if !errors.As(err, &empty) {
		t.Fatalf("expected bounded retry for empty model output, got %v", err)
	}
}

func TestCodexFilesystemContentPassesThroughExactly(t *testing.T) {
	tools := []agent.ToolDefinition{{Name: "filesystem"}}
	content := "Notes\n\n" + "```python\nprint(\"Hello\")\n```\n"
	reply, err := json.Marshal(map[string]any{
		"text": "",
		"calls": []map[string]any{{
			"name":           "filesystem",
			"arguments_json": `{"operation":"write","path":"notes.md","expected_sha256":"previous"}`,
			"file_content":   content,
		}},
	})
	if err != nil {
		t.Fatal(err)
	}
	turn, err := decodeCodexToolResponse(agent.Turn{Text: string(reply)}, tools)
	if err != nil || len(turn.ToolCalls) != 1 {
		t.Fatalf("got %v, %v", turn, err)
	}
	var args map[string]string
	if err := json.Unmarshal(turn.ToolCalls[0].Arguments, &args); err != nil || args["content"] != content || args["expected_sha256"] != "previous" {
		t.Fatalf("incorrect write arguments: %s, %v", turn.ToolCalls[0].Arguments, err)
	}
}

func TestCodexMalformedArgumentsRetryWithoutExposingToolCalls(t *testing.T) {
	tools := []agent.ToolDefinition{{Name: "filesystem"}}
	for _, reply := range []string{
		`{"text":"partial","calls":[{"name":"filesystem","arguments_json":"{\"operation\":\"read\",\"path\":\"notes.md\"}"},{"name":"filesystem","arguments_json":"{malformed"}]}`,
		`{"text":"","calls":[{"name":"filesystem","arguments_json":"{\"operation\":\"write\"}","file_content":null}]}`,
		`{"text":"","calls":[{"name":"filesystem","arguments_json":"{\"operation\":\"write\",\"content\":\"original\"}","file_content":"duplicate"}]}`,
		`{"text":"","calls":[{"name":"filesystem","arguments_json":"{\"operation\":\"read\"}","file_content":"unexpected"}]}`,
	} {
		turn, err := decodeCodexToolResponse(agent.Turn{Text: reply}, tools)
		if !agent.IsMalformedToolCall(err) || !agent.IsTransient(err) || turn.Text != "" || len(turn.ToolCalls) != 0 {
			t.Fatalf("got %v, %v", turn, err)
		}
	}
}

func TestCodexModelReplaysToolResultsAsCorrelatedHistory(t *testing.T) {
	history, input, err := codexModelInput([]agent.Message{
		{Role: agent.RoleUser, Content: "Read the file and draft a brief."},
		{Role: agent.RoleAgent, ToolCalls: []agent.ToolCall{{ID: "read-one", Name: "read_file", Arguments: json.RawMessage(`{"path":"rehearsal.txt"}`)}}},
		{Role: agent.RoleTool, ToolCallID: "read-one", ToolName: "read_file", Content: "The rehearsal is at 14:20."},
	})
	if err != nil || len(history) != 3 || input == "" || history[0]["role"] != "user" {
		t.Fatalf("history=%+v input=%q err=%v", history, input, err)
	}
	if history[1]["type"] != "function_call" || history[1]["call_id"] != "read-one" ||
		history[2]["type"] != "function_call_output" || history[2]["call_id"] != "read-one" ||
		history[2]["output"] != "The rehearsal is at 14:20." {
		t.Fatalf("tool history lost correlation: %+v", history)
	}
}

func TestCodexModelRejectsNativeSideEffectsAndHonorsCancellation(t *testing.T) {
	for _, event := range []string{
		`{"id":10,"method":"item/commandExecution/requestApproval","params":{"threadId":"own","turnId":"turn"}}`,
		`{"method":"item/started","params":{"threadId":"own","turnId":"turn","item":{"type":"mcpToolCall"}}}`,
	} {
		wire := &rpcWire{events: make(chan json.RawMessage, 1)}
		wire.events <- json.RawMessage(event)
		if _, err := readCodexModelTurn(context.Background(), wire, "own", "turn"); err == nil {
			t.Fatalf("accepted native action: %s", event)
		}
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	wire := &rpcWire{events: make(chan json.RawMessage)}
	if _, err := readCodexModelTurn(ctx, wire, "own", "turn"); !errors.Is(err, context.Canceled) {
		t.Fatalf("cancelled model turn: %v", err)
	}
}

func TestCodexModelReturnsCompletedTextAndUsageForOwnedTurn(t *testing.T) {
	wire := &rpcWire{events: make(chan json.RawMessage, 4)}
	for _, event := range []string{
		`{"method":"item/completed","params":{"threadId":"own","turnId":"turn","item":{"type":"agentMessage","text":"result"}}}`,
		`{"method":"item/completed","params":{"threadId":"other","turnId":"turn","item":{"type":"agentMessage","text":"unrelated"}}}`,
		`{"method":"thread/tokenUsage/updated","params":{"threadId":"own","turnId":"turn","tokenUsage":{"total":{"inputTokens":40,"outputTokens":12}}}}`,
		`{"method":"turn/completed","params":{"threadId":"own","turn":{"id":"turn","status":"completed"}}}`,
	} {
		wire.events <- json.RawMessage(event)
	}
	turn, err := readCodexModelTurn(context.Background(), wire, "own", "turn")
	if err != nil || turn.Text != "result" || !turn.Usage.Reported || turn.Usage.InputTokens != 40 || turn.Usage.OutputTokens != 12 {
		t.Fatalf("turn=%+v err=%v", turn, err)
	}
}
