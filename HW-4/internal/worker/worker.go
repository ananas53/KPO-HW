package worker

import (
	"context"
	"log/slog"
	"time"
)

const (
	idleDelay   = 200 * time.Millisecond
	retryDelay  = time.Second
	stepTimeout = 10 * time.Second
)

func Wait(ctx context.Context, delay time.Duration) bool {
	timer := time.NewTimer(delay)
	defer timer.Stop()

	select {
	case <-ctx.Done():
		return false
	case <-timer.C:
		return true
	}
}

func Run(ctx context.Context, name string, step func(context.Context) (bool, error)) {
	for ctx.Err() == nil {
		attempt, cancel := context.WithTimeout(ctx, stepTimeout)
		processed, err := step(attempt)
		cancel()

		if err != nil {
			if ctx.Err() == nil {
				slog.Warn("worker error", "worker", name, "error", err)
			}
			Wait(ctx, retryDelay)
		} else if !processed {
			Wait(ctx, idleDelay)
		}
	}
}
