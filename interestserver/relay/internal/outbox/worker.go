package outbox

import (
	"context"
	"errors"
	"fmt"
	"hash/fnv"
	"log"
	"sync"
	"time"

	"interestserver/relay/internal/config"
	"interestserver/relay/internal/model"

	"github.com/ThreeDotsLabs/watermill/message"
	"github.com/cenkalti/backoff/v5"
)

type job struct {
	id  uint64
	msg *message.Message
}

type WorkerPool struct {
	queues    []chan job
	publisher message.Publisher
	topic     string
	outbox    model.CountOutboxModel
	cfg       config.DispatchConfig
	acks      chan uint64
	workers   sync.WaitGroup
	flushed   chan struct{}
	failed    context.Context
	fail      context.CancelCauseFunc

	// 只有调度协程修改 active。确认协程先记下已完成的 id，下一页查询前再移除。
	active    map[uint64]struct{}
	mu        sync.Mutex
	completed []uint64
}

func newWorkerPool(cfg config.DispatchConfig, topic string, pub message.Publisher, outbox model.CountOutboxModel) *WorkerPool {
	ctx, cancel := context.WithCancelCause(context.Background())
	p := &WorkerPool{
		cfg: cfg, topic: topic, publisher: pub, outbox: outbox,
		queues: make([]chan job, cfg.Workers), acks: make(chan uint64, cfg.BatchSize),
		flushed: make(chan struct{}), failed: ctx, fail: cancel, active: make(map[uint64]struct{}),
	}
	for i := range p.queues {
		p.queues[i] = make(chan job, cfg.QueueSize)
	}
	return p
}

func (p *WorkerPool) start(ctx context.Context) {
	go p.confirm(ctx)
	for _, q := range p.queues {
		p.workers.Go(func() {
			for j := range q {
				if p.failed.Err() != nil {
					return
				}
				err := retry(ctx, func() error {
					if cause := context.Cause(p.failed); cause != nil {
						return backoff.Permanent(cause)
					}
					return p.publisher.Publish(p.topic, j.msg)
				})
				if err != nil {
					p.fail(fmt.Errorf("publish outbox %d: %w", j.id, err))
					return
				}
				// 队列满时等待回写，限制尚未确认的消息数量。
				select {
				case p.acks <- j.id:
				case <-p.flushed:
					return
				}
			}
		})
	}
}

func (p *WorkerPool) getIndex(contentID string) int {
	h := fnv.New32a()
	_, _ = h.Write([]byte(contentID))
	return int(uint64(h.Sum32()) % uint64(len(p.queues)))
}

// 只有读取待投递记录的协程可以提交和关闭队列。
func (p *WorkerPool) submit(ctx context.Context, j job) error {
	q := p.queues[p.getIndex(j.msg.Metadata.Get("content_id"))]
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-p.failed.Done():
		return context.Cause(p.failed)
	case q <- j:
		p.active[j.id] = struct{}{}
		return nil
	}
}

func (p *WorkerPool) reap() {
	p.mu.Lock()
	for _, id := range p.completed {
		delete(p.active, id)
	}
	p.completed = p.completed[:0]
	p.mu.Unlock()
}

func (p *WorkerPool) confirm(ctx context.Context) {
	defer close(p.flushed)
	tick := time.NewTicker(p.cfg.FlushInterval)
	defer tick.Stop()
	ids := make([]uint64, 0, p.cfg.BatchSize)
	flush := func() bool {
		if len(ids) == 0 {
			return true
		}
		err := retry(ctx, func() error {
			// 停机时仍给最后一批写入一次独立的执行时间。
			writeCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			return p.outbox.MarkPublished(writeCtx, ids)
		})
		if err != nil {
			p.fail(fmt.Errorf("confirm %d outbox rows starting at %d: %w", len(ids), ids[0], err))
			return false
		}
		p.mu.Lock()
		p.completed = append(p.completed, ids...)
		p.mu.Unlock()
		ids = ids[:0]
		return true
	}
	for {
		select {
		case id, ok := <-p.acks:
			if !ok {
				flush()
				return
			}
			ids = append(ids, id)
			if len(ids) == p.cfg.BatchSize && !flush() {
				return
			}
		case <-tick.C:
			if !flush() {
				return
			}
		}
	}
}

func (p *WorkerPool) stop() error {
	for _, q := range p.queues {
		close(q)
	}
	p.workers.Wait()
	close(p.acks)
	<-p.flushed
	return context.Cause(p.failed)
}

// 发送与回写分开重试。重试耗尽则结束本轮，让下一轮从数据库恢复。
func retry(ctx context.Context, op func() error) error {
	var last error
	_, err := backoff.Retry(ctx, func() (struct{}, error) {
		last = op()
		return struct{}{}, last
	}, backoff.WithMaxTries(4), backoff.WithNotify(func(err error, d time.Duration) {
		log.Printf("outbox retry in %s: %v", d, err)
	}))
	if err != nil {
		return errors.Join(last, context.Cause(ctx))
	}
	return nil
}
