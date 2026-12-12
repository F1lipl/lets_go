package consumer

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"

	"countserver/rpc/internal/config"
	"countserver/rpc/internal/svc"

	"github.com/segmentio/kafka-go"
	"github.com/zeromicro/go-zero/core/logx"
)

type messageReader interface {
	FetchMessage(context.Context) (kafka.Message, error)
	CommitMessages(context.Context, ...kafka.Message) error
	Close() error
}

type KafkaConsumer struct {
	config     config.KafkaConsumerConfig
	store      eventStore
	openReader func() messageReader

	mu        sync.Mutex
	stopFetch context.CancelFunc
	stopWork  context.CancelFunc
	done      chan struct{}
	runErr    error
}

func NewKafkaConsumer(s *svc.ServiceContext) *KafkaConsumer {
	return &KafkaConsumer{
		config: s.Config.KafkaConsumer,
		store:  s.Redis,
		openReader: func() messageReader {
			return kafka.NewReader(s.Config.KafkaConsumer.ReaderConfig())
		},
	}
}

// Start runs a single consumer until the parent is canceled or Stop is called.
func (k *KafkaConsumer) Start(parent context.Context) error {
	k.mu.Lock()
	defer k.mu.Unlock()
	if k.done != nil {
		return errors.New("Kafka consumer already started")
	}
	cfg := k.config.ReaderConfig()
	if k.config.DedupTTL < time.Second {
		return errors.New("KafkaConsumer.DedupTTL must be at least one second")
	}
	if cfg.GroupID == "" {
		return errors.New("Kafka consumer group is required")
	}
	if err := cfg.Validate(); err != nil {
		return err
	}

	fetchCtx, stopFetch := context.WithCancel(parent)
	workCtx, stopWork := context.WithCancel(context.WithoutCancel(parent))
	k.stopFetch, k.stopWork = stopFetch, stopWork
	k.done = make(chan struct{})
	go func() {
		defer close(k.done)
		defer stopWork()
		defer stopFetch()
		k.runErr = k.run(fetchCtx, workCtx)
		if k.runErr != nil {
			consumerStops.Inc()
			logx.Errorf("Kafka consumer stopped: %v", k.runErr)
		}
	}()
	return nil
}

// Stop interrupts polling and retries, allowing the current operation to finish.
func (k *KafkaConsumer) Stop(ctx context.Context) error {
	k.mu.Lock()
	done, stopFetch, stopWork := k.done, k.stopFetch, k.stopWork
	k.mu.Unlock()
	if done == nil {
		return nil
	}
	stopFetch()
	select {
	case <-done:
		return k.runErr
	case <-ctx.Done():
		stopWork()
		return ctx.Err()
	}
}

func (k *KafkaConsumer) run(fetchCtx, workCtx context.Context) error {
	err := retry(fetchCtx, "reopen", reopenReader, func() error {
		if fetchCtx.Err() != nil {
			return nil
		}
		reader := k.openReader()
		err := k.consume(fetchCtx, workCtx, reader)
		if closeErr := reader.Close(); closeErr != nil {
			logx.Errorf("close Kafka reader: %v", closeErr)
		}
		if fetchCtx.Err() != nil {
			return nil
		}
		if reopenReader(err) {
			restarts.Inc()
		}
		return err
	})
	if fetchCtx.Err() != nil {
		return nil
	}
	return err
}

func (k *KafkaConsumer) consume(fetchCtx, workCtx context.Context, reader messageReader) error {
	for fetchCtx.Err() == nil {
		var msg kafka.Message
		err := retry(fetchCtx, "fetch", retryKafka, func() error {
			var err error
			msg, err = reader.FetchMessage(fetchCtx)
			return err
		})
		if err != nil {
			return fmt.Errorf("fetch: %w", err)
		}
		if fetchCtx.Err() != nil {
			return fetchCtx.Err()
		}

		// Once processing starts, even a concurrent shutdown allows one commit.
		if err := k.handleMessage(fetchCtx, workCtx, &msg); err != nil {
			return fmt.Errorf("handle %s[%d] offset %d: %w", msg.Topic, msg.Partition, msg.Offset, err)
		}
		if err := workCtx.Err(); err != nil {
			return err
		}
		if err := retry(fetchCtx, "commit", retryKafka, func() error {
			return reader.CommitMessages(workCtx, msg)
		}); err != nil {
			return fmt.Errorf("commit %s[%d] offset %d: %w", msg.Topic, msg.Partition, msg.Offset, err)
		}
		recordCommit(msg)
	}
	return fetchCtx.Err()
}
