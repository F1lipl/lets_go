package outbox

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"interestserver/internal/event"
	"interestserver/relay/internal/svc"

	"github.com/ThreeDotsLabs/watermill/message"
	"github.com/go-mysql-org/go-mysql/canal"
)

type OutboxHandler struct {
	canal.DummyEventHandler
	WorkerPool *WorkerPool
}

func NewOutboxHandler(sc *svc.ServiceContext) *OutboxHandler {
	return &OutboxHandler{
		WorkerPool: newWorkerPool(8, 256, sc.Config.KafkaCfg.Topic, sc.KafkaCountPublisher),
	}
}

// Stop 等待已接收的任务结束。调用方应在此后再关闭共享的 Kafka Publisher。
func (h *OutboxHandler) Stop() error {
	return h.WorkerPool.Stop()
}

func (h *OutboxHandler) OnRow(e *canal.RowsEvent) error {
	if e.Action != canal.InsertAction {
		return nil
	}
	idx := e.Table.FindColumn("payload")
	if idx < 0 {
		return fmt.Errorf("table %s has no payload column", e.Table)
	}
	// 先校验整批，避免到最后一行才发现 JSON 格式有误。
	msgs := make([]*message.Message, len(e.Rows))
	for i, row := range e.Rows {
		if idx >= len(row) {
			return fmt.Errorf("outbox row %d: missing payload", i)
		}
		raw, ok := row[idx].(string)
		if !ok {
			return fmt.Errorf("outbox row %d: unexpected payload type %T", i, row[idx])
		}
		msg, err := makeMessage([]byte(raw))
		if err != nil {
			return fmt.Errorf("outbox row %d: %w", i, err)
		}
		msgs[i] = msg
	}
	// Canal 按顺序调用 OnRow，整批收到投递结果后才能向它返回成功。
	return h.publishBatch(context.Background(), msgs)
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

func (h *OutboxHandler) publishBatch(ctx context.Context, msgs []*message.Message) error {
	pending := make([]<-chan error, 0, len(msgs))
	var firstErr error
	for i, msg := range msgs {
		done, err := h.WorkerPool.Submit(ctx, msg)
		if err != nil {
			firstErr = fmt.Errorf("submit row %d: %w", i, err)
			break
		}
		pending = append(pending, done)
	}
	// 即使中途提交失败，也要等之前已经入队的任务全部返回。
	for i, done := range pending {
		if err := <-done; err != nil && firstErr == nil {
			firstErr = fmt.Errorf("outbox row %d: %w", i, err)
		}
	}
	return firstErr
}
