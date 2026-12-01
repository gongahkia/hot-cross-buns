package agent

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"
)

func TestRetryDecisionRespectsDeadlineAndPartialResponse(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	busy := HTTPStatusErrorWithRetry(503, errors.New("private provider detail"), 45*time.Second)
	for _, test := range []struct {
		partial bool
		want    string
	}{{false, "deadline"}, {true, "partial_response"}} {
		var observed *RetryDiagnostic
		retry, err := retryProvider(ctx, busy, 1, 3, test.partial, Event{}, func(event Event) { observed = event.Retry })
		if err != nil || retry || observed == nil || observed.Decision != test.want || observed.HTTPStatus != 503 || observed.DelayMS != 45000 {
			t.Fatalf("observed %+v, retry=%v, error=%v", observed, retry, err)
		}
	}
}

func TestCancellationInterruptsProviderBackoff(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	busy := HTTPStatusErrorWithRetry(503, errors.New("unavailable"), time.Minute)
	retry, err := retryProvider(ctx, busy, 1, 3, false, Event{}, func(Event) { cancel() })
	if retry || !errors.Is(err, context.Canceled) {
		t.Fatalf("retry=%v, error=%v", retry, err)
	}
}

func TestHTTPStatusErrorMarksOnlyRetryableStatuses(t *testing.T) {
	permanent := HTTPStatusError(400, errString("HTTP 400: invalid_request"))
	if IsTransient(permanent) {
		t.Fatalf("400 marked transient: %v", permanent)
	}
	tooMany := HTTPStatusError(429, errString("HTTP 429: rate limit reached"))
	if !IsTransient(tooMany) || tooMany.Error() != "HTTP 429: rate limit reached" {
		t.Fatalf("429 = %v", tooMany)
	}
	unavailable := HTTPStatusError(503, errString("HTTP 503"))
	if !IsTransient(unavailable) {
		t.Fatalf("503 not transient: %v", unavailable)
	}
}

type errString string

func (e errString) Error() string { return string(e) }

func TestProviderStatusSurvivesErrorWrappingWithoutLosingDiagnostics(t *testing.T) {
	diagnostic := errors.New("original diagnostic")
	for _, code := range []int{400, 401, 402, 403, 404, 429, 503} {
		wrapped := fmt.Errorf("turn failed: %w", HTTPStatusError(code, diagnostic))
		var status ProviderHTTPError
		if !errors.As(wrapped, &status) || status.Status != code || !errors.Is(wrapped, diagnostic) {
			t.Fatal(code, wrapped)
		}
	}
	if HTTPStatusError(401, nil) != nil {
		t.Fatal("nil failure was invented")
	}
}

func TestQuotaDiagnosticTakesPrecedenceOverRetryableHTTPStatus(t *testing.T) {
	diagnostic := ProviderRequestError{Diagnostic: ProviderDiagnostic{Status: 429, Type: "insufficient_quota"}}
	err := HTTPStatusErrorWithRetry(429, diagnostic, 1)
	var status ProviderHTTPError
	if IsTransient(err) || !errors.As(err, &status) || status.Status != 429 || !ProviderDiagnosticFrom(err).QuotaExhausted() {
		t.Fatalf("quota failure lost its classification: %v", err)
	}
}
