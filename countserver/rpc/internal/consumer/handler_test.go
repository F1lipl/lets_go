package consumer

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"testing"
	"testing/synctest"
	"time"

	"countserver/rpc/internal/config"
	"countserver/rpc/internal/svc"

	"github.com/zeromicro/go-zero/core/stores/redis/redistest"
)

type fakeStore struct {
	update func(context.Context) error
	save   func() error
}

func (s fakeStore) EvalCtx(ctx context.Context, _ string, _ []string, _ ...any) (any, error) {
	return "updated", s.update(ctx)
}

func (s fakeStore) HsetnxCtx(context.Context, string, string, string) (bool, error) {
	return true, s.save()
}

const likeEvent = `{"event_id":"a","content_id":"42","count_type":"likes_count","delta":1}`

func TestMalformedEventSavedOnce(t *testing.T) {
	s := &svc.ServiceContext{Redis: redistest.CreateRedis(t)}
	s.Config.KafkaConsumer.Group = "counts"
	k := NewCountHandler(s)
	msg := Message{Topic: "events", Partition: 2, Offset: 42, Value: []byte("bad json")}
	for range 2 {
		if err := k.HandleMessage(t.Context(), msg); err != nil {
			t.Fatal(err)
		}
	}
	records, err := s.Redis.Hgetall("count:failed:counts:events:2")
	if err != nil || len(records) != 1 {
		t.Fatalf("failed events: %v, %v", records, err)
	}
	var record struct{ Value []byte }
	if err := json.Unmarshal([]byte(records["42"]), &record); err != nil || string(record.Value) != "bad json" {
		t.Fatalf("record: %v, %v", record, err)
	}
}

func TestCountReplayAndUnlike(t *testing.T) {
	s := &svc.ServiceContext{Redis: redistest.CreateRedis(t)}
	s.Config.KafkaConsumer.DedupTTL = time.Hour
	k := NewCountHandler(s)
	unlike := `{"event_id":"b","content_id":"42","count_type":"likes_count","delta":-1}`
	for i, payload := range []string{likeEvent, likeEvent, unlike, likeEvent, unlike} {
		msg := Message{Offset: int64(i), Value: []byte(payload)}
		if err := k.HandleMessage(t.Context(), msg); err != nil {
			t.Fatal(err)
		}
		want := "0"
		if i < 2 {
			want = "1"
		}
		if got, err := s.Redis.Hget("42", "likes_count"); err != nil || got != want {
			t.Fatalf("step %d: count=%q want %s err=%v", i, got, want, err)
		}
	}
	if ttl, err := s.Redis.Ttl("count:seen:{42}:a"); err != nil || ttl <= 0 || ttl > 3600 {
		t.Fatalf("unexpected dedup ttl=%d err=%v", ttl, err)
	}
}

func TestInvalidCounterSavedWithoutDedupMarker(t *testing.T) {
	for _, initial := range []string{"wrongtype", "bad", "9223372036854775807", "0"} {
		t.Run(initial, func(t *testing.T) {
			s := &svc.ServiceContext{Redis: redistest.CreateRedis(t)}
			s.Config.KafkaConsumer = config.KafkaConsumerConfig{Group: "counts", DedupTTL: time.Hour}
			if initial == "wrongtype" {
				if err := s.Redis.Set("42", "string"); err != nil {
					t.Fatal(err)
				}
			} else if err := s.Redis.Hset("42", "likes_count", initial); err != nil {
				t.Fatal(err)
			}
			msg := Message{Topic: "events", Value: []byte(likeEvent)}
			if initial == "0" {
				msg.Value = []byte(`{"event_id":"a","content_id":"42","count_type":"likes_count","delta":-1}`)
			}
			if err := NewCountHandler(s).HandleMessage(t.Context(), msg); err != nil {
				t.Fatal(err)
			}
			if saved, err := s.Redis.Hget("count:failed:counts:events:0", "0"); err != nil || saved == "" {
				t.Fatalf("missing failure: %q, %v", saved, err)
			}
			if seen, err := s.Redis.Exists("count:seen:{42}:a"); seen || err != nil {
				t.Fatalf("unexpected marker: %v, %v", seen, err)
			}
			if initial != "wrongtype" {
				if got, err := s.Redis.Hget("42", "likes_count"); err != nil || got != initial {
					t.Fatalf("counter changed: %s, %v", got, err)
				}
			}
		})
	}
}

func TestFailureStoreErrorReturned(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		failure := errors.New("invalid failure store")
		saves := 0
		h := CountHandler{store: fakeStore{save: func() error {
			saves++
			if saves == 1 {
				return io.EOF
			}
			return failure
		}}}
		err := h.HandleMessage(t.Context(), Message{Topic: "events", Value: []byte("bad json")})
		if !errors.Is(err, failure) || saves != 2 {
			t.Fatalf("saves=%d err=%v", saves, err)
		}
	})
}

func TestUpdateRetryAndCancellation(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()
		calls := 0
		h := CountHandler{
			config: config.KafkaConsumerConfig{DedupTTL: time.Hour},
			store: fakeStore{update: func(context.Context) error {
				calls++
				if calls == 2 {
					cancel()
				}
				return context.DeadlineExceeded
			}},
		}
		err := h.HandleMessage(ctx, Message{Value: []byte(likeEvent)})
		if !errors.Is(err, context.Canceled) || calls != 2 {
			t.Fatalf("calls=%d err=%v", calls, err)
		}
	})
}
