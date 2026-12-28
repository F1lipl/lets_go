package outbox

import (
	"context"
	"errors"
	"fmt"
	"hash/fnv"
	"sync"

	"github.com/ThreeDotsLabs/watermill/message"
)

var ErrStopped = errors.New("outbox worker pool stopped")

type job struct {
	msg  *message.Message
	done chan error
}

type WorkerPool struct {
	queues    []chan job
	topic     string
	publisher message.Publisher

	// 发布失败时通知所有分片。正常停机时仍要把队列发完。
	failed context.Context
	fail   context.CancelCauseFunc

	stopping chan struct{}
	gate     sync.RWMutex
	once     sync.Once
	workers  sync.WaitGroup
}

func newWorkerPool(n, size int, topic string, pub message.Publisher) *WorkerPool {
	if n <= 0 || size < 0 {
		panic("invalid outbox worker count or queue size")
	}
	ctx, cancel := context.WithCancelCause(context.Background())
	p := &WorkerPool{
		queues:    make([]chan job, n),
		topic:     topic,
		publisher: pub,
		failed:    ctx,
		fail:      cancel,
		stopping:  make(chan struct{}),
	}
	for i := range p.queues {
		q := make(chan job, size)
		p.queues[i] = q
		p.workers.Go(func() { p.run(q) })
	}
	return p
}

func (p *WorkerPool) getIndex(contentID string) int {
	h := fnv.New32a()
	_, _ = h.Write([]byte(contentID))
	return int(uint64(h.Sum32()) % uint64(len(p.queues)))
}

func (p *WorkerPool) run(q <-chan job) {
	for j := range q {
		err := context.Cause(p.failed)
		if err == nil {
			if e := p.publisher.Publish(p.topic, j.msg); e != nil {
				err = fmt.Errorf("publish event %s: %w", j.msg.UUID, e)
				p.fail(err)
			}
		}
		// 即使已经失败，也要给每个已接收的任务一次答复。
		j.done <- err
	}
}

// Submit 的 ctx 只控制等待入队的时间。入队后不要再修改 msg。
// 返回的通道只读一次，收到 nil 才表示 Publish 成功。
func (p *WorkerPool) Submit(ctx context.Context, msg *message.Message) (<-chan error, error) {
	if msg == nil || msg.UUID == "" || msg.Metadata.Get("content_id") == "" {
		return nil, errors.New("missing event_id or content_id")
	}
	if p.publisher == nil || p.topic == "" {
		return nil, errors.New("missing publisher or topic")
	}
	p.gate.RLock()
	defer p.gate.RUnlock()
	select {
	case <-p.stopping:
		return nil, ErrStopped
	default:
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if err := context.Cause(p.failed); err != nil {
		return nil, err
	}

	q := p.queues[p.getIndex(msg.Metadata.Get("content_id"))]
	done := make(chan error, 1)
	select {
	case q <- job{msg: msg, done: done}:
		return done, nil
	case <-ctx.Done():
		return nil, ctx.Err()
	case <-p.stopping:
		return nil, ErrStopped
	case <-p.failed.Done():
		return nil, context.Cause(p.failed)
	}
}

// Stop 可以重复调用。先唤醒正在等队列空位的提交者，再等他们退出。
func (p *WorkerPool) Stop() error {
	p.once.Do(func() {
		close(p.stopping)
		p.gate.Lock()
		for _, q := range p.queues {
			close(q)
		}
		p.gate.Unlock()
		p.workers.Wait()
	})
	return context.Cause(p.failed)
}
