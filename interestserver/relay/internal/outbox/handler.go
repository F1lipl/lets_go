package outbox

import (
	"encoding/json"
	"fmt"
	"interestserver/relay/internal/event"
	"interestserver/relay/internal/svc"

	"github.com/ThreeDotsLabs/watermill/message"
	"github.com/go-mysql-org/go-mysql/canal"
)

type OutboxHandler struct {
	canal.DummyEventHandler
	svcCtx  *svc.ServiceContext
	pending []*message.Message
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
	for _, row := range e.Rows {
		payload, err := e.Table.GetColumnValue("payload", row)
		if err != nil {
			return err
		}
		err = h.publishMessage(payload.(string))
		fmt.Println(payload)
	}
	return nil
}

func (h *OutboxHandler) publishMessage(payload string) error {
	var countEvent event.CountEvent
	err := json.Unmarshal([]byte(payload), &countEvent)
	if err != nil {
		return err
	}
	msg := message.NewMessage(countEvent.EventID, []byte(payload))
	msg.Metadata.Set("content_id", countEvent.ContentID)
	err = h.svcCtx.KafkaCountPublisher.Publish(
		h.svcCtx.Config.KafkaCfg.Topic,
		msg,
	)
	return nil
}
