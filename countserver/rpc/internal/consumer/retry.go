package consumer

import (
	"context"
	"errors"
	"io"
	"net"
	"syscall"
	"time"

	"github.com/cenkalti/backoff/v5"
	"github.com/redis/go-redis/v9"
	"github.com/segmentio/kafka-go"
	"github.com/zeromicro/go-zero/core/breaker"
	"github.com/zeromicro/go-zero/core/logx"
)

func reopenReader(err error) bool {
	return errors.Is(err, io.EOF) || errors.Is(err, io.ErrClosedPipe) ||
		errors.Is(err, kafka.ErrGroupClosed) || errors.Is(err, kafka.ErrGenerationEnded) ||
		errors.Is(err, kafka.IllegalGeneration) || errors.Is(err, kafka.UnknownMemberId) ||
		errors.Is(err, kafka.RebalanceInProgress)
}

func transientIO(err error) bool {
	var e net.Error
	return errors.Is(err, context.DeadlineExceeded) || errors.Is(err, io.ErrUnexpectedEOF) ||
		errors.Is(err, syscall.ECONNRESET) || errors.Is(err, syscall.ECONNREFUSED) ||
		errors.Is(err, syscall.EPIPE) || (errors.As(err, &e) && (e.Timeout() || e.Temporary()))
}

func retryKafka(err error) bool {
	var e kafka.Error
	if errors.As(err, &e) {
		return e.Temporary()
	}
	return !reopenReader(err) && transientIO(err)
}

func retryRedis(err error) bool {
	return transientIO(err) || errors.Is(err, io.EOF) || errors.Is(err, io.ErrClosedPipe) ||
		errors.Is(err, breaker.ErrServiceUnavailable) || errors.Is(err, redis.ErrPoolTimeout) ||
		errors.Is(err, redis.ErrPoolExhausted) || redis.IsLoadingError(err) ||
		redis.IsReadOnlyError(err) || redis.IsClusterDownError(err) || redis.IsTryAgainError(err) ||
		redis.IsMasterDownError(err) || redis.IsMaxClientsError(err) || redis.IsNoReplicasError(err)
}

func retry(ctx context.Context, stage string, retryable func(error) bool, run func() error) error {
	// The library caps the base interval before jitter: 750ms ± 1/3 starts
	// at 0.5–1s, and 22.5s ± 1/3 keeps the longest wait at 30s.
	policy := &backoff.ExponentialBackOff{
		InitialInterval:     750 * time.Millisecond,
		Multiplier:          2,
		RandomizationFactor: 1.0 / 3,
		MaxInterval:         22_500 * time.Millisecond,
	}
	operation := func() (struct{}, error) {
		err := run()
		if err != nil && !retryable(err) {
			err = backoff.Permanent(err)
		}
		return struct{}{}, err
	}
	notify := func(err error, delay time.Duration) {
		retries.Inc(stage)
		logx.Errorf("Kafka %s failed, retrying in %s: %v", stage, delay, err)
	}
	_, err := backoff.Retry(ctx, operation,
		backoff.WithBackOff(policy),
		backoff.WithMaxElapsedTime(0),
		backoff.WithNotify(notify),
	)
	return err
}
