package agent

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"
)

func TestStructuredContractRepairsOnceWithoutToolsOrAuthority(t *testing.T) {
	type decision struct {
		Kind string `json:"kind"`
	}
	model := &scriptedModel{turns: []Turn{{Text: `{"kind":"bad","kind":"ok"}`}, {Text: `{"kind":"ok"}`}}}
	contract := OutputContract{Name: "decision", Schema: json.RawMessage(`{"type":"object"}`)}
	got, err := CompleteStructured(context.Background(), model, TurnRequest{}, contract, func(d decision) error {
		if d.Kind != "ok" {
			return errors.New("bad kind")
		}
		return nil
	})
	if err != nil || got.Kind != "ok" {
		t.Fatal(got, err)
	}
	for _, text := range []string{`{"kind":"ok","extra":true}`, `{"kind":"ok"} {}`, `{"kind":"bad","kind":"ok"}`} {
		if _, err := DecodeStructured[decision](Turn{Text: text}, 1024, nil); err == nil {
			t.Fatal("accepted ambiguous output", text)
		}
	}
	model = &scriptedModel{turns: []Turn{{Text: `not JSON`}, {Text: `not JSON`}}}
	if _, err := CompleteStructured[decision](context.Background(), model, TurnRequest{}, contract, nil); !errors.Is(err, ErrStructuredOutput) {
		t.Fatal(err)
	}
}

func TestStructuredTraceRecordsValidationRejectionBeforeRetry(t *testing.T) {
	var events []Event
	ctx := WithStructuredTrace(context.Background(), func(event Event) { events = append(events, event) }, time.Now, 1)
	model := &scriptedModel{turns: []Turn{{Text: `{"code":"unverified"}`}, {Text: `{"code":"expected"}`}}}
	contract := OutputContract{Name: "fixture", Schema: json.RawMessage(`{"type":"object"}`)}
	_, err := CompleteStructured(ctx, model, TurnRequest{}, contract, func(value map[string]string) error {
		if value["code"] != "expected" {
			return errors.New("private validation details")
		}
		return nil
	})
	if err != nil || len(events) != 4 || events[1].Outcome != "failed" || events[1].Failure == nil || events[1].Failure.Reason != "structured_validation" ||
		events[2].Attempt != 2 || events[3].Outcome != "completed" || events[3].Failure != nil || events[1].Text != "" {
		t.Fatalf("events = %+v, error = %v", events, err)
	}
}

func TestToolFreeRecoverySharesLimitWithOutputRepair(t *testing.T) {
	var events []Event
	ctx := WithStructuredTrace(context.Background(), func(event Event) { events = append(events, event) }, time.Now, 1)
	busy := HTTPStatusErrorWithRetry(503, errors.New("private provider detail"), time.Millisecond)
	model := &scriptedModel{failures: []error{busy}, turns: []Turn{{Text: `invalid`}, {Text: `{"kind":"ok"}`}}}
	contract := OutputContract{Name: "fixture", Schema: json.RawMessage(`{"type":"object"}`)}
	got, err := CompleteStructured[map[string]string](ctx, model, TurnRequest{}, contract, nil)
	if err != nil || got["kind"] != "ok" || len(model.requests) != 3 {
		t.Fatalf("got %v with %d calls: %v", got, len(model.requests), err)
	}
	if len(events) != 7 || events[2].Retry == nil || events[2].Retry.Decision != "scheduled" || events[2].Retry.HTTPStatus != 503 || events[6].Attempt != 3 {
		t.Fatalf("missing retry and attempt evidence: %+v", events)
	}
	if model.requests[0].System != model.requests[1].System || model.requests[2].System != model.requests[1].System+structuredRepairInstruction || len(model.requests[2].Messages) != len(model.requests[0].Messages) {
		t.Fatal("transport retry changed the request or consumed the output repair")
	}
	for _, limit := range []int{1, 2} {
		contract.MaxAttempts = limit
		model = &scriptedModel{failures: []error{busy, busy}}
		if _, err := CompleteStructured[map[string]string](context.Background(), model, TurnRequest{}, contract, nil); !IsTransient(err) || len(model.requests) != limit {
			t.Fatalf("explicit %d-call limit returned %v with %d calls", limit, err, len(model.requests))
		}
	}
}

func TestCompletionEnvelopeDoesNotTurnPartialWorkIntoSuccess(t *testing.T) {
	result := CompletionResult("Some findings", []string{"source/a.md", "source/a.md"}, errors.New("provider failed"))
	if result.Status != "partial" || !result.FollowUpRequired || len(result.Evidence) != 1 {
		t.Fatal(result)
	}
	result = CompletionResult("Done", nil, context.Canceled)
	if result.Status != "cancelled" {
		t.Fatal(result)
	}
}
