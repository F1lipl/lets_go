package outbox

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"interestserver/relay/internal/config"
	"interestserver/relay/internal/model"

	"github.com/ThreeDotsLabs/watermill/message"
	"github.com/go-mysql-org/go-mysql/canal"
)

type testPublisher func(string, *message.Message) error

func (p testPublisher) Publish(topic string, msgs ...*message.Message) error {
	return p(topic, msgs[0])
}
func (testPublisher) Close() error { return nil }

type memoryStore struct {
	mu         sync.Mutex
	rows       []model.Row
	writes     [][]uint64
	failWrites int
}

func (*memoryStore) Close() error { return nil }

func (s *memoryStore) Pending(_ context.Context, after uint64, limit int) ([]model.Row, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var result []model.Row
	for _, r := range s.rows {
		if r.ID > after {
			result = append(result, r)
		}
		if len(result) == limit {
			break
		}
	}
	return result, nil
}

func (s *memoryStore) MarkPublished(_ context.Context, ids []uint64) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.writes = append(s.writes, slices.Clone(ids))
	if s.failWrites > 0 {
		s.failWrites--
		return errors.New("write failure")
	}
	s.rows = slices.DeleteFunc(s.rows, func(r model.Row) bool { return slices.Contains(ids, r.ID) })
	return nil
}

func row(id uint64, post string) model.Row {
	return model.Row{ID: id, Payload: []byte(fmt.Sprintf(`{"event_id":"e%d","content_id":"%s","count_type":"likes_count","delta":1}`, id, post))}
}

func testHandler(s model.CountOutboxModel, pub testPublisher) *OutboxHandler {
	cfg := config.DispatchConfig{Workers: 2, QueueSize: 2, BatchSize: 2, FlushInterval: time.Second, ScanInterval: 10 * time.Second}
	return &OutboxHandler{pool: newWorkerPool(cfg, "counts", pub, s), notify: make(chan struct{}, 1)}
}

func startTest(t *testing.T, h *OutboxHandler) (context.CancelFunc, <-chan error) {
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan error, 1)
	go func() { done <- h.Run(ctx) }()
	synctest.Wait()
	return cancel, done
}

func TestCanalNonBlockingAndNoDuplicateWhileInFlight(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s := &memoryStore{}
		release := make(chan struct{})
		calls := 0
		h := testHandler(s, func(topic string, m *message.Message) error {
			calls++
			if topic != "counts" || m.UUID != "e1" || m.Metadata.Get("content_id") != "A" || string(m.Payload) != string(row(1, "A").Payload) {
				t.Error("wrong message")
			}
			<-release
			return nil
		})
		cancel, done := startTest(t, h)
		s.rows = []model.Row{row(1, "A")}
		h.OnRow(&canal.RowsEvent{Action: canal.UpdateAction})
		synctest.Wait()
		if calls != 0 {
			t.Fatal("update started a scan")
		}
		for range 5 {
			h.OnRow(&canal.RowsEvent{Action: canal.InsertAction})
			synctest.Wait()
		}
		if calls != 1 || len(s.writes) != 0 {
			t.Fatal("expected a single blocked publish")
		}
		close(release)
		synctest.Wait()
		h.OnRow(&canal.RowsEvent{Action: canal.InsertAction})
		synctest.Wait()
		if calls != 1 || len(s.writes) != 0 {
			t.Fatal("republished before batch confirmation")
		}
		cancel()
		if err := <-done; err != nil || len(s.rows) != 0 || len(s.writes) != 1 {
			t.Fatalf("shutdown: %v, writes=%v", err, s.writes)
		}
	})
}

func TestStartupPaginationTimerAndMissedNotification(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s := &memoryStore{rows: []model.Row{row(1, "A"), row(2, "A"), row(4, "A")}}
		var calls []string
		h := testHandler(s, func(_ string, m *message.Message) error { calls = append(calls, m.UUID); return nil })
		cancel, done := startTest(t, h)
		s.mu.Lock()
		first := slices.Clone(s.writes)
		s.mu.Unlock()
		if len(first) != 1 || !slices.Equal(first[0], []uint64{1, 2}) {
			t.Fatalf("writes=%v", first)
		}
		time.Sleep(time.Second)
		synctest.Wait()
		s.mu.Lock()
		if len(s.rows) != 0 {
			t.Error("timer did not flush tail")
		}
		s.rows = []model.Row{row(3, "A")}
		s.mu.Unlock()
		time.Sleep(11 * time.Second)
		synctest.Wait()
		cancel()
		if err := <-done; err != nil || !slices.Equal(calls, []string{"e1", "e2", "e4", "e3"}) || len(s.rows) != 0 {
			t.Fatalf("err=%v calls=%v", err, calls)
		}
	})
}

func TestInvalidPayloadRemainsPending(t *testing.T) {
	for _, raw := range []string{"{", `{"content_id":"p"}`, `{"event_id":"e"}`} {
		s := &memoryStore{rows: []model.Row{{ID: 1, Payload: []byte(raw)}}}
		h := testHandler(s, func(_ string, _ *message.Message) error { t.Error("invalid payload published"); return nil })
		if h.Run(t.Context()) == nil || len(s.writes) > 0 {
			t.Fatal("expected invalid row to stay pending")
		}
	}
}
