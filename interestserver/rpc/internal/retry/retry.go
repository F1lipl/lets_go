package retry

import (
	"context"
	"time"

	"github.com/cenkalti/backoff/v5"
)

// Package retry provides cancellable exponential backoff for repeatable operations.

// Policy can be shared across calls. A nil Retryable disables retries.
type Policy struct {
	Retryable       func(error) bool
	MaxAttempts     uint          // Includes the initial attempt. Zero means no limit.
	InitialInterval time.Duration // Base delay before jitter. Defaults to 750ms.
	Notify          func(error, time.Duration)
}

// Do returns the operation's result and stops on cancellation or a non-retryable error.
func Do[T any](ctx context.Context, p Policy, run func() (T, error)) (T, error) {
	initial := p.InitialInterval
	if initial <= 0 {
		initial = 750 * time.Millisecond
	}
	// Each call owns its backoff state. A 22.5s base plus jitter caps waits at 30s.
	const maxBase = 22500 * time.Millisecond
	delay := &backoff.ExponentialBackOff{
		InitialInterval:     min(initial, maxBase),
		Multiplier:          2,
		RandomizationFactor: 1.0 / 3,
		MaxInterval:         maxBase,
	}
	result, err := backoff.Retry(ctx, func() (T, error) {
		if err := context.Cause(ctx); err != nil {
			var zero T
			return zero, backoff.Permanent(err)
		}
		result, err := run()
		if err != nil && (p.Retryable == nil || !p.Retryable(err)) {
			return result, backoff.Permanent(err)
		}
		return result, err
	}, backoff.WithBackOff(delay), backoff.WithMaxTries(p.MaxAttempts),
		backoff.WithMaxElapsedTime(0), backoff.WithNotify(p.Notify))
	// backoff checks MaxTries before unwrapping a permanent error on the last attempt.
	if permanent, ok := err.(*backoff.PermanentError); ok {
		return result, permanent.Unwrap()
	}
	return result, err
}
