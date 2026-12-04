package workrun

import (
	"context"
	"sync"
	"time"
)

type workClockKey struct{}

type workClock struct {
	ctx       context.Context
	cancel    context.CancelCauseFunc
	mu        sync.Mutex
	timer     *time.Timer
	deadline  time.Time
	remaining time.Duration
	reviews   int
}

type workClockContext struct{ context.Context }

func (c workClockContext) Err() error {
	if context.Cause(c.Context) == context.DeadlineExceeded {
		return context.DeadlineExceeded
	}
	return c.Context.Err()
}

func newWorkClock(parent context.Context, deadline time.Time) (context.Context, *workClock) {
	ctx, cancel := context.WithCancelCause(parent)
	clock := &workClock{ctx: ctx, cancel: cancel}
	clock.mu.Lock()
	clock.arm(deadline)
	clock.mu.Unlock()
	// Context deadlines are immutable. The caller's deadline stays on the
	// context, and the active Work budget cancels through its own timer.
	return context.WithValue(workClockContext{ctx}, workClockKey{}, clock), clock
}

// arm is called with mu held. A callback from a stopped timer must not expire
// a budget that has since been paused or resumed.
func (c *workClock) arm(deadline time.Time) {
	c.deadline = deadline
	delay := time.Until(deadline)
	if delay <= 0 {
		c.cancel(context.DeadlineExceeded)
		return
	}
	var timer *time.Timer
	timer = time.AfterFunc(delay, func() {
		c.mu.Lock()
		defer c.mu.Unlock()
		if c.timer == timer {
			c.cancel(context.DeadlineExceeded)
		}
	})
	c.timer = timer
}

func (c *workClock) stop() {
	if c.timer != nil {
		c.timer.Stop()
		c.timer = nil
	}
}

func (c *workClock) close() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.stop()
	c.cancel(context.Canceled)
}

func (c *workClock) checkpointDeadline() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.reviews > 0 {
		return time.Now().Add(c.remaining)
	}
	return c.deadline
}

func pauseWorkForReview(ctx context.Context) func() {
	clock, ok := ctx.Value(workClockKey{}).(*workClock)
	if !ok {
		return func() {}
	}
	clock.mu.Lock()
	defer clock.mu.Unlock()
	if clock.ctx.Err() != nil {
		return func() {}
	}
	if clock.reviews == 0 {
		clock.remaining = time.Until(clock.deadline)
		if clock.remaining <= 0 {
			clock.cancel(context.DeadlineExceeded)
			return func() {}
		}
		clock.stop()
	}
	clock.reviews++
	return sync.OnceFunc(func() {
		clock.mu.Lock()
		defer clock.mu.Unlock()
		clock.reviews--
		if clock.reviews == 0 && clock.ctx.Err() == nil {
			clock.arm(time.Now().Add(clock.remaining))
		}
	})
}
