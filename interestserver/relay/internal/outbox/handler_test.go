package outbox

import (
	"errors"
	"testing"

	"interestserver/relay/internal/svc"

	"github.com/ThreeDotsLabs/watermill/message"
	"github.com/go-mysql-org/go-mysql/canal"
	"github.com/go-mysql-org/go-mysql/schema"
)

type testPublisher func(string, *message.Message) error

func (p testPublisher) Publish(topic string, msgs ...*message.Message) error {
	return p(topic, msgs[0])
}

func (testPublisher) Close() error { return nil }

func TestOnRowStopsOnPublishFailure(t *testing.T) {
	const payload = `{"event_id":"evt","content_id":"post","count_type":"likes_count","delta":1}`
	failed := errors.New("publish failed")
	calls := 0
	sc := &svc.ServiceContext{}
	sc.Config.KafkaCfg.Topic = "counts"
	sc.KafkaCountPublisher = testPublisher(func(topic string, msg *message.Message) error {
		calls++
		if topic != "counts" || msg.UUID != "evt" || msg.Metadata.Get("content_id") != "post" || string(msg.Payload) != payload {
			t.Error("unexpected outgoing message")
		}
		if calls == 2 {
			return failed
		}
		return nil
	})
	e := &canal.RowsEvent{
		Action: canal.InsertAction,
		Table:  &schema.Table{Columns: []schema.TableColumn{{Name: "id"}, {Name: "payload"}}},
		Rows:   [][]any{{1, payload}, {2, payload}, {3, payload}},
	}
	h := NewOutboxHandler(sc)
	defer h.Stop()
	err := h.OnRow(e)
	if !errors.Is(err, failed) || calls != 2 {
		t.Fatalf("calls=%d err=%v", calls, err)
	}
}

func TestOnRowInvalidPayload(t *testing.T) {
	sc := &svc.ServiceContext{}
	sc.Config.KafkaCfg.Topic = "counts"
	sc.KafkaCountPublisher = testPublisher(func(_ string, msg *message.Message) error {
		t.Errorf("published %s from invalid or ignored batch", msg.UUID)
		return nil
	})
	h := NewOutboxHandler(sc)
	defer h.Stop()
	valid := []any{`{"event_id":"evt","content_id":"post"}`}
	e := &canal.RowsEvent{
		Action: canal.InsertAction,
		Table:  &schema.Table{Columns: []schema.TableColumn{{Name: "payload"}}},
	}
	for _, row := range [][]any{{nil}, {42}, {}, {"{"}, {`{"event_id":"evt"}`}, {`{"content_id":"post"}`}} {
		e.Rows = [][]any{valid, row}
		if err := h.OnRow(e); err == nil {
			t.Errorf("expected error for %v", row)
		}
	}
	e.Action = canal.UpdateAction
	e.Rows = [][]any{valid}
	if err := h.OnRow(e); err != nil {
		t.Fatalf("update should be ignored: %v", err)
	}
}

func TestOnRowAfterStop(t *testing.T) {
	sc := &svc.ServiceContext{}
	sc.Config.KafkaCfg.Topic = "counts"
	sc.KafkaCountPublisher = testPublisher(func(_ string, _ *message.Message) error { return nil })
	h := NewOutboxHandler(sc)
	e := &canal.RowsEvent{
		Action: canal.InsertAction,
		Table:  &schema.Table{Columns: []schema.TableColumn{{Name: "payload"}}},
		Rows:   [][]any{{`{"event_id":"evt","content_id":"post"}`}},
	}
	if err := h.OnRow(e); err != nil {
		t.Error(err)
	}
	if err := h.Stop(); err != nil {
		t.Fatal(err)
	}
	if err := h.OnRow(e); !errors.Is(err, ErrStopped) {
		t.Fatalf("expected stopped pool error, got %v", err)
	}
}
