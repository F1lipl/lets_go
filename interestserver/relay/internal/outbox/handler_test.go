package outbox

import (
	"errors"
	"testing"

	"interestserver/relay/internal/svc"

	"github.com/ThreeDotsLabs/watermill/message"
	"github.com/go-mysql-org/go-mysql/canal"
	"github.com/go-mysql-org/go-mysql/schema"
)

type testPublisher struct {
	message.Publisher
	send func(string, *message.Message) error
}

func (p testPublisher) Publish(topic string, msgs ...*message.Message) error {
	return p.send(topic, msgs[0])
}

func TestOnRowStopsOnPublishFailure(t *testing.T) {
	const payload = `{"event_id":"evt","content_id":"post","count_type":"likes_count","delta":1}`
	failed := errors.New("publish failed")
	calls := 0
	sc := &svc.ServiceContext{}
	sc.Config.KafkaCfg.Topic = "counts"
	sc.KafkaCountPublisher = testPublisher{send: func(topic string, msg *message.Message) error {
		calls++
		if topic != "counts" || msg.UUID != "evt" || msg.Metadata.Get("content_id") != "post" || string(msg.Payload) != payload {
			t.Fatal("unexpected outgoing message")
		}
		if calls == 2 {
			return failed
		}
		return nil
	}}
	e := &canal.RowsEvent{
		Action: canal.InsertAction,
		Table:  &schema.Table{Columns: []schema.TableColumn{{Name: "id"}, {Name: "payload"}}},
		Rows:   [][]any{{1, payload}, {2, payload}, {3, payload}},
	}
	err := NewOutboxHandler(sc).OnRow(e)
	if !errors.Is(err, failed) || calls != 2 {
		t.Fatalf("calls=%d err=%v", calls, err)
	}
}

func TestOnRowInvalidPayload(t *testing.T) {
	h := NewOutboxHandler(&svc.ServiceContext{})
	e := &canal.RowsEvent{
		Action: canal.InsertAction,
		Table:  &schema.Table{Columns: []schema.TableColumn{{Name: "payload"}}},
	}
	for _, row := range [][]any{{nil}, {42}, {}, {"{"}} {
		e.Rows = [][]any{row}
		if err := h.OnRow(e); err == nil {
			t.Errorf("expected error for %v", row)
		}
	}
	e.Action = canal.UpdateAction
	if err := h.OnRow(e); err != nil {
		t.Fatalf("update should be ignored: %v", err)
	}
}
