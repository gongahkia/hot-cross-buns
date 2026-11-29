package cliagent

import (
	"context"
	"errors"
)

// Native diagnostics have their own credential-aware activity surface.
func safePresentationError(err error) error {
	switch {
	case err == nil:
		return nil
	case errors.Is(err, context.Canceled):
		return context.Canceled
	case errors.Is(err, context.DeadlineExceeded):
		return context.DeadlineExceeded
	default:
		return errors.New("Local agent failed. See its output for the diagnostic.")
	}
}
