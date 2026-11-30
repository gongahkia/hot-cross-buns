package agent

import (
	"context"
	"time"
)

// ModelTiming distinguishes client observations from provider-reported phases.
// A nil duration means that phase was unavailable for this request.
type ModelTiming struct {
	HTTPMS              *float64 `json:"http_ms,omitempty"`
	ConnectionMS        *float64 `json:"connection_ms,omitempty"`
	RequestWrittenMS    *float64 `json:"request_written_ms,omitempty"`
	FirstResponseByteMS *float64 `json:"first_response_byte_ms,omitempty"`
	ResponseHeadersMS   *float64 `json:"response_headers_ms,omitempty"`
	ResponseBodyMS      *float64 `json:"response_body_ms,omitempty"`
	DeadlineRemainingMS *float64 `json:"deadline_remaining_ms,omitempty"`
	HTTPPhase           string   `json:"http_phase,omitempty"`
	HTTPFailure         string   `json:"http_failure,omitempty"`
	FirstTextMS         *float64 `json:"first_text_ms,omitempty"`
	ProviderTotalMS     *float64 `json:"provider_total_ms,omitempty"`
	ModelLoadMS         *float64 `json:"model_load_ms,omitempty"`
	PromptProcessingMS  *float64 `json:"prompt_processing_ms,omitempty"`
	GenerationMS        *float64 `json:"generation_ms,omitempty"`
}

func Milliseconds(duration time.Duration) *float64 {
	value := float64(duration) / float64(time.Millisecond)
	return &value
}

// ObserveHTTP annotates a returned turn without changing its content or error.
func (t *Turn) ObserveHTTP(start, headers time.Time) {
	if t.Timing == nil {
		t.Timing = &ModelTiming{}
	}
	t.Timing.HTTPMS = Milliseconds(time.Since(start))
	if !headers.IsZero() {
		t.Timing.ResponseHeadersMS = Milliseconds(headers.Sub(start))
	}
}

type structuredTraceKey struct{}

type structuredTrace struct {
	sink EventSink
	now  func() time.Time
	step int
}

// WithStructuredTrace links a tool-free structured call to the enclosing run.
func WithStructuredTrace(ctx context.Context, sink EventSink, now func() time.Time, step int) context.Context {
	if sink == nil {
		return ctx
	}
	return context.WithValue(ctx, structuredTraceKey{}, structuredTrace{sink, now, step})
}
