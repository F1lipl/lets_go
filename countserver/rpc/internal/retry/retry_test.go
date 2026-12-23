package retry

import (
	"context"
	"errors"
	"fmt"
	"io"
	"testing"
	"testing/synctest"
	"time"
)

func TestDoRetriesTransientErrors(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var attempts int
		var wait time.Duration
		start := time.Now()
		value, err := Do(t.Context(), Policy{
			Retryable: IsTransientRedis,
			Notify: func(err error, delay time.Duration) {
				wait += delay
			},
		}, func() (int, error) {
			attempts++
			if attempts == 1 {
				return 0, fmt.Errorf("read: %w", io.EOF)
			}
			return 42, nil
		})
		if err != nil || value != 42 || attempts != 2 {
			t.Fatalf("value=%d err=%v attempts=%d", value, err, attempts)
		}
		if wait < 500*time.Millisecond || wait > time.Second || time.Since(start) != wait {
			t.Fatalf("wait=%v elapsed=%v", wait, time.Since(start))
		}
	})
}

func TestDoStops(t *testing.T) {
	invalid := errors.New("invalid count")
	for _, tc := range []struct {
		name            string
		check           func(error) bool
		err             error
		limit, attempts uint
	}{
		{"no classifier", nil, io.EOF, 2, 1},
		{"permanent", IsTransientRedis, invalid, 2, 1},
		{"single attempt", IsTransientRedis, invalid, 1, 1},
		{"limit reached", IsTransientRedis, io.EOF, 2, 2},
	} {
		t.Run(tc.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				var attempts, notifications uint
				_, err := Do(t.Context(), Policy{
					Retryable:   tc.check,
					MaxAttempts: tc.limit,
					Notify:      func(error, time.Duration) { notifications++ },
				}, func() (int, error) {
					attempts++
					return 0, tc.err
				})
				if err != tc.err || attempts != tc.attempts || notifications != tc.attempts-1 {
					t.Fatalf("err=%v attempts=%d notifications=%d", err, attempts, notifications)
				}
			})
		})
	}
}

func TestDoCancellation(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()
		time.AfterFunc(time.Millisecond, cancel)
		attempts := 0
		run := func() (int, error) {
			attempts++
			return 0, io.EOF
		}
		for i := 0; i < 2; i++ {
			_, err := Do(ctx, Policy{Retryable: IsTransientRedis}, run)
			if !errors.Is(err, context.Canceled) || attempts != 1 {
				t.Fatalf("err=%v attempts=%d", err, attempts)
			}
		}
	})
}
