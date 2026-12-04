package workrun

import (
	"context"
	"errors"
	"testing"
	"time"
)

func TestWorkClockStillEnforcesActiveBudget(t *testing.T) {
	ctx, clock := newWorkClock(t.Context(), time.Now().Add(30*time.Millisecond))
	defer clock.close()
	select {
	case <-ctx.Done():
		if !errors.Is(ctx.Err(), context.DeadlineExceeded) {
			t.Fatalf("active budget ended with %v", ctx.Err())
		}
	case <-time.After(2 * time.Second):
		t.Fatal("active budget did not expire")
	}
}

func TestWorkClockKeepsParentDeadlineDuringReview(t *testing.T) {
	parent, cancel := context.WithTimeout(t.Context(), 50*time.Millisecond)
	defer cancel()
	ctx, clock := newWorkClock(parent, time.Now().Add(time.Minute))
	defer clock.close()
	resume := pauseWorkForReview(ctx)
	defer resume()
	select {
	case <-ctx.Done():
		if !errors.Is(ctx.Err(), context.DeadlineExceeded) {
			t.Fatalf("caller deadline ended with %v", ctx.Err())
		}
	case <-time.After(2 * time.Second):
		t.Fatal("approval wait ignored the caller's deadline")
	}
}
