package outbox

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"interestserver/internal/event"
	"interestserver/relay/internal/svc"

	"github.com/ThreeDotsLabs/watermill/message"
	"github.com/go-mysql-org/go-mysql/canal"
)

type OutboxHandler struct {
	canal.DummyEventHandler
	pool   *WorkerPool
	notify chan struct{}
}

func NewOutboxHandler(sc *svc.ServiceContext) *OutboxHandler {
	return &OutboxHandler{
		pool:   newWorkerPool(sc.Config.Dispatch, sc.Config.KafkaCfg.Topic, sc.KafkaCountPublisher, sc.Outbox),
		notify: make(chan struct{}, 1),
	}
}

// 通知可以合并，事件本身保存在 Outbox。回写 published_at 的 UPDATE 不触发调度。
func (h *OutboxHandler) OnRow(e *canal.RowsEvent) error {
	if e.Action == canal.InsertAction {
		select {
		case h.notify <- struct{}{}:
		default:
		}
	}
	return nil
}

// Run 只调用一次。首次扫描覆盖停机期间的积压，定时扫描补偿遗漏的通知。
func (h *OutboxHandler) Run(ctx context.Context) (err error) {
	p := h.pool
	p.start(ctx)
	defer func() { err = errors.Join(err, p.stop()) }()
	ticker := time.NewTicker(p.cfg.ScanInterval)
	defer ticker.Stop()
	for {
		if err := h.scan(ctx); err != nil {
			if ctx.Err() != nil && errors.Is(err, ctx.Err()) {
				return nil
			}
			return err
		}
		select {
		case <-ctx.Done():
			return nil
		case <-p.failed.Done():
			return nil // stop 返回具体错误
		case <-h.notify:
		case <-ticker.C:
		}
	}
}

func (h *OutboxHandler) scan(ctx context.Context) error {
	p := h.pool
	var after uint64
	for {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if p.failed.Err() != nil {
			return nil
		}
		// 查询前清理已确认项，避免查询过程中刚回写的旧行再次入队。
		p.reap()
		// 中途取消 MySQL 查询会关闭连接，影响停机时最后一批回写。
		readCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
		rows, err := p.outbox.Pending(readCtx, after, p.cfg.BatchSize)
		cancel()
		if err != nil {
			p.fail(fmt.Errorf("read pending outbox: %w", err))
			return nil
		}
		for _, row := range rows {
			after = row.ID
			if _, ok := p.active[row.ID]; ok {
				continue
			}
			msg, err := makeMessage(row.Payload)
			if err != nil {
				return fmt.Errorf("invalid outbox row %d: %w", row.ID, err)
			}
			if err := p.submit(ctx, job{id: row.ID, msg: msg}); err != nil {
				return err
			}
		}
		if len(rows) < p.cfg.BatchSize {
			return nil
		}
	}
}

func makeMessage(payload []byte) (*message.Message, error) {
	var ev event.CountEvent
	if err := json.Unmarshal(payload, &ev); err != nil {
		return nil, err
	}
	if ev.EventID == "" || ev.ContentID == "" {
		return nil, errors.New("missing event_id or content_id")
	}
	msg := message.NewMessage(ev.EventID, payload)
	msg.Metadata.Set("content_id", ev.ContentID)
	return msg, nil
}
