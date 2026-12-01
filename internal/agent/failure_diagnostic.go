package agent

import (
	"context"
	"errors"
	"io"
	"net"
	"syscall"
	"time"
)

// FailureDiagnostic retains a host-defined reason and optional context
// estimates without copying prompts, output, or provider error text.
type FailureDiagnostic struct {
	Reason  string         `json:"reason"`
	Context *ContextBounds `json:"context,omitempty"`
}

type ContextBounds struct {
	EstimatedInput int `json:"estimated_input_tokens"`
	AvailableInput int `json:"available_input_tokens"`
}

type contextLimitError struct {
	message string
	bounds  ContextBounds
}

func (e contextLimitError) Error() string { return e.message }

// IsTimeout reports both caller deadlines and network timeouts.
func IsTimeout(err error) bool {
	var transport net.Error
	return errors.Is(err, context.DeadlineExceeded) || errors.As(err, &transport) && transport.Timeout()
}

// DescribeFailure projects only stable diagnostic codes from errors.
func DescribeFailure(err error) *FailureDiagnostic {
	if err == nil {
		return nil
	}
	var limit contextLimitError
	var structured structuredOutputError
	var empty EmptyModelOutput
	var status ProviderHTTPError
	result := &FailureDiagnostic{Reason: "execution_error"}
	switch {
	case errors.As(err, &limit):
		result.Reason, result.Context = "context_limit", &limit.bounds
	case errors.Is(err, context.Canceled):
		result.Reason = "cancelled"
	case errors.Is(err, context.DeadlineExceeded):
		result.Reason = "context_deadline"
	case errors.Is(err, ErrBudget):
		result.Reason = "model_budget"
	case errors.As(err, &structured):
		result.Reason = structured.reason
	case errors.Is(err, ErrStructuredOutput):
		result.Reason = "structured_output"
	case errors.As(err, &empty):
		result.Reason = "empty_model_output"
	case IsMalformedToolCall(err):
		result.Reason = "malformed_tool_call"
	case errors.As(err, &status):
		result.Reason = "provider_http_status"
	case errors.Is(err, syscall.ECONNREFUSED):
		result.Reason = "connection_refused"
	case IsTransient(err) && (errors.Is(err, syscall.ECONNRESET) || errors.Is(err, syscall.EPIPE) || errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF)):
		result.Reason = "connection_interrupted"
	case IsTimeout(err):
		result.Reason = "http_timeout"
	}
	return result
}

func modelAttemptFinished(at time.Time, step, attempt int, turn Turn, err error) Event {
	failure := DescribeFailure(err)
	if failure != nil && turn.Timing != nil && turn.Timing.HTTPFailure != "" {
		failure.Reason = turn.Timing.HTTPFailure
	}
	return Event{Kind: EventModelAttemptFinished, At: at, Step: step, Attempt: attempt,
		Outcome: outcomeName(err), Usage: &turn.Usage, Timing: turn.Timing,
		ProviderDiagnostic: ProviderDiagnosticFrom(err), Failure: failure}
}
