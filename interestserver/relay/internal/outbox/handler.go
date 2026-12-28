package outbox

import (
	"encoding/json"
	"fmt"

	"interestserver/internal/event"
	"interestserver/relay/internal/svc"

	"github.com/ThreeDotsLabs/watermill/message"
	"github.com/go-mysql-org/go-mysql/canal"
)

type OutboxHandler struct {
	canal.DummyEventHandler
	svcCtx *svc.ServiceContext
	//pending []*message.Message
}

func NewOutboxHandler(svcCtx *svc.ServiceContext) *OutboxHandler {
	return &OutboxHandler{
		svcCtx: svcCtx,
	}
}

func (h *OutboxHandler) OnRow(e *canal.RowsEvent) error {
	if e.Action != canal.InsertAction {
		return nil
	}
	idx := e.Table.FindColumn("payload")
	if idx < 0 {
		return fmt.Errorf("table %s has no payload column", e.Table)
	}
	for i, row := range e.Rows {
		if idx >= len(row) {
			return fmt.Errorf("outbox row %d: missing payload", i)
		}
		raw, ok := row[idx].(string)
		if !ok {
			return fmt.Errorf("outbox row %d: unexpected payload type %T", i, row[idx])
		}
		//现在是串行的，等会写个线程池异步投递去
		if err := h.publishMessage([]byte(raw)); err != nil {
			return fmt.Errorf("outbox row %d: %w", i, err)
		}
	}
	return nil
}

func (h *OutboxHandler) publishMessage(payload []byte) error {
	var countEvent event.CountEvent
	if err := json.Unmarshal(payload, &countEvent); err != nil {
		return err
	}
	msg := message.NewMessage(countEvent.EventID, payload)
	msg.Metadata.Set("content_id", countEvent.ContentID)

	return h.svcCtx.KafkaCountPublisher.Publish(
		h.svcCtx.Config.KafkaCfg.Topic,
		msg,
	)
}
