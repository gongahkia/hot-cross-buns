package agent

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"unicode/utf8"
)

// OutputContract describes host-owned output shape, never executable authority.
// Adapters without native schema support still use the same local validation.
type OutputContract struct {
	MaxAttempts int             `json:"-"`
	MaxBytes    int             `json:"-"`
	Name        string          `json:"name"`
	Schema      json.RawMessage `json:"schema"`
}

var ErrStructuredOutput = errors.New("model output failed its structured contract")

type structuredOutputError struct{ reason string }

func (structuredOutputError) Error() string { return ErrStructuredOutput.Error() }
func (structuredOutputError) Unwrap() error { return ErrStructuredOutput }

// StructuredSystem includes the schema instructions that count against input context.
func StructuredSystem(system string, contract OutputContract) string {
	return system + "\nReturn one JSON object, no Markdown or tool calls, matching this host-owned output schema:\n" + string(contract.Schema)
}

const structuredRepairInstruction = "The previous response failed the output contract. Return only one JSON object matching the requested schema and original request. Do not call tools or claim authorization. This is the final repair attempt."

// StructuredRepairTokens is the additional input cost of one repair message.
func StructuredRepairTokens(policy ContextPolicy) int {
	return policy.RequestTokens(TurnRequest{Messages: []Message{{Role: RoleUser, Content: structuredRepairInstruction}}}) - policy.RequestTokens(TurnRequest{})
}

func DecodeStructured[T any](turn Turn, limit int, validate func(T) error) (T, error) {
	var value T
	if len(turn.ToolCalls) > 0 {
		return value, structuredOutputError{"unexpected_structured_tool_call"}
	}
	if limit < 1 || bytes.Equal(bytes.TrimSpace([]byte(turn.Text)), []byte("null")) || len(turn.Text) > limit || !utf8.ValidString(turn.Text) {
		return value, structuredOutputError{"structured_format"}
	}
	dec := json.NewDecoder(bytes.NewBufferString(turn.Text))
	dec.DisallowUnknownFields()
	if dec.Decode(&value) != nil || dec.Decode(new(any)) != io.EOF {
		return value, structuredOutputError{"structured_format"}
	}
	// Duplicate keys are ambiguous even when encoding/json accepts the last one.
	tokens := json.NewDecoder(bytes.NewBufferString(turn.Text))
	tokens.UseNumber()
	if uniqueJSON(tokens, 0) != nil {
		return value, structuredOutputError{"structured_format"}
	}
	if validate != nil && validate(value) != nil {
		return value, structuredOutputError{"structured_validation"}
	}
	return value, nil
}
func uniqueJSON(dec *json.Decoder, depth int) error {
	if depth > 64 {
		return ErrStructuredOutput
	}
	token, err := dec.Token()
	if err != nil {
		return err
	}
	delimiter, ok := token.(json.Delim)
	if !ok {
		return nil
	}
	switch delimiter {
	case '{':
		keys := map[string]bool{}
		for dec.More() {
			key, err := dec.Token()
			if err != nil {
				return err
			}
			name, ok := key.(string)
			if !ok || keys[name] {
				return ErrStructuredOutput
			}
			keys[name] = true
			if err := uniqueJSON(dec, depth+1); err != nil {
				return err
			}
		}
	case '[':
		for dec.More() {
			if err := uniqueJSON(dec, depth+1); err != nil {
				return err
			}
		}
	default:
		return ErrStructuredOutput
	}
	_, err = dec.Token()
	return err
}
func CompleteStructured[T any](ctx context.Context, model Model, request TurnRequest, contract OutputContract, validate func(T) error) (T, error) {
	var zero T
	if model == nil || contract.Name == "" || len(contract.Schema) > 64*1024 || !json.Valid(contract.Schema) {
		return zero, ErrStructuredOutput
	}
	attempts := contract.MaxAttempts
	if attempts == 0 {
		attempts = 2
	}
	if attempts < 1 || attempts > 2 {
		return zero, ErrStructuredOutput
	}
	limit := contract.MaxBytes
	if limit == 0 {
		limit = 96 * 1024
	}
	if limit < 1 || limit > 96*1024 {
		return zero, ErrStructuredOutput
	}
	if len(request.Tools) > 0 || request.Computer != nil {
		return zero, ErrStructuredOutput
	}
	request.System = StructuredSystem(request.System, contract)
	request.Output = &contract
	request.Messages = cloneMessages(request.Messages)
	lastErr := ErrStructuredOutput
	for attempt := 0; attempt < attempts; attempt++ {
		result, retry, err := completeChecked(ctx, model, request, attempt+1, func(turn Turn) (T, error) {
			return DecodeStructured(turn, limit, validate)
		})
		lastErr = err
		if lastErr == nil {
			return result, nil
		}
		if !retry {
			return zero, lastErr
		}
		request.Messages = append(request.Messages, Message{Role: RoleUser, Content: structuredRepairInstruction})
	}
	return zero, lastErr
}

// CompleteText submits one tool-free turn and validates its final text before
// recording the attempt as successful.
func CompleteText[T any](ctx context.Context, model Model, request TurnRequest, attempt int, decode func(string) (T, error)) (T, error) {
	value, _, err := completeChecked(ctx, model, request, attempt, func(turn Turn) (T, error) {
		if len(turn.ToolCalls) != 0 {
			var zero T
			return zero, errors.New("unexpected tool call in a text response")
		}
		return decode(turn.Text)
	})
	return value, err
}

func completeChecked[T any](ctx context.Context, model Model, request TurnRequest, attempt int, decode func(Turn) (T, error)) (T, bool, error) {
	var value T
	if err := ctx.Err(); err != nil {
		return value, false, err
	}
	trace, tracing := ctx.Value(structuredTraceKey{}).(structuredTrace)
	if tracing {
		trace.sink(Event{Kind: EventModelAttemptStarted, At: trace.now(), Step: trace.step, Attempt: attempt})
	}
	turn, providerErr := model.Complete(ctx, request)
	err := providerErr
	if err == nil {
		err = ctx.Err()
		if err == nil {
			value, err = decode(turn)
		}
	}
	if tracing {
		trace.sink(modelAttemptFinished(trace.now(), trace.step, attempt, turn, err))
	}
	return value, providerErr == nil && ctx.Err() == nil && len(turn.ToolCalls) == 0, err
}
