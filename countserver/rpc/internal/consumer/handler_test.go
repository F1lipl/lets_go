package consumer

import (
	"context"
	"errors"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"countserver/rpc/internal/config"
	"countserver/rpc/internal/svc"

	"github.com/ThreeDotsLabs/watermill/message"
	"github.com/ThreeDotsLabs/watermill/message/router/middleware"
	"github.com/zeromicro/go-zero/core/stores/redis/redistest"
)

type fakeStore struct {
	update func(context.Context) error
}

func (s fakeStore) EvalCtx(ctx context.Context, _ string, _ []string, _ ...any) (any, error) {
	return "updated", s.update(ctx)
}

const likeEvent = `{"event_id":"a","content_id":"42","count_type":"likes_count","delta":1}`

func TestEventErrors(t *testing.T) {
	for _, tc := range []struct {
		payload string
		want    *deadLetterError
	}{
		{" ", ErrEmptyPayload},
		{"null", ErrEmptyPayload},
		{"{", ErrInvalidJSON},
		{`{"delta":"1"}`, ErrInvalidField},
		{`{"delta":9223372036854775808}`, ErrInvalidField},
		{`{"event_id":" "}`, ErrMissingEventID},
		{`{"event_id":"a"}`, ErrMissingContentID},
		{`{"event_id":"a","content_id":"42"}`, ErrMissingCountType},
		{strings.Replace(likeEvent, "likes_count", "like_count", 1), ErrUnknownCountType},
		{strings.Replace(likeEvent, `"delta":1`, `"delta":0`, 1), ErrInvalidDelta},
	} {
		t.Run(tc.want.code, func(t *testing.T) {
			msg := &message.Message{Payload: []byte(tc.payload)}
			err := (&CountHandler{}).Consumer(msg)
			if !errors.Is(err, tc.want) || !errors.Is(err, tc.want.kind) || !shouldDeadLetter(err) || msg.Metadata.Get("count_error_code") != tc.want.code {
				t.Fatalf("err=%v metadata=%v", err, msg.Metadata)
			}
		})
	}
}

func TestCountReplayAndUnlike(t *testing.T) {
	s := &svc.ServiceContext{Redis: redistest.CreateRedis(t)}
	s.Config.KafkaCfg.DedupTTL = time.Hour
	k := NewCountHandler(s)
	unlike := `{"event_id":"b","content_id":"42","count_type":"likes_count","delta":-1}`
	for i, payload := range []string{likeEvent, likeEvent, unlike, likeEvent, unlike} {
		msg := message.NewMessage("msg", []byte(payload))
		if err := k.Consumer(msg); err != nil {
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

func TestCounterFailuresWithoutDedupMarker(t *testing.T) {
	for initial, want := range map[string]*deadLetterError{
		"wrongtype":           ErrCounterWrongType,
		"bad":                 ErrCounterFormat,
		"9223372036854775807": ErrCounterOverflow,
		"0":                   ErrCounterNegative,
	} {
		t.Run(initial, func(t *testing.T) {
			s := &svc.ServiceContext{Redis: redistest.CreateRedis(t)}
			s.Config.KafkaCfg = config.KafkaConsumerConfig{Group: "counts", DedupTTL: time.Hour}
			if initial == "wrongtype" {
				if err := s.Redis.Set("42", "string"); err != nil {
					t.Fatal(err)
				}
			} else if err := s.Redis.Hset("42", "likes_count", initial); err != nil {
				t.Fatal(err)
			}
			msg := message.NewMessage("a", []byte(likeEvent))
			if initial == "0" {
				msg.Payload = []byte(`{"event_id":"a","content_id":"42","count_type":"likes_count","delta":-1}`)
			}
			err := NewCountHandler(s).Consumer(msg)
			if !errors.Is(err, want) || !errors.Is(err, ErrInvalidCount) || !shouldDeadLetter(err) || msg.Metadata.Get("count_error_code") != want.code {
				t.Fatalf("want %v got %v metadata=%v", want, err, msg.Metadata)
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

type testPublisher struct {
	msg   *message.Message
	topic string
	err   error
}

func (p *testPublisher) Publish(topic string, msgs ...*message.Message) error {
	p.topic, p.msg = topic, msgs[0]
	return p.err
}

func (p *testPublisher) Close() error { return nil }

func TestPoisonQueue(t *testing.T) {
	storeErr := errors.New("redis failed")
	publishErr := errors.New("publish failed")
	for _, tc := range []struct {
		name, payload                 string
		storeErr, publishErr, wantErr error
		wantDLQ                       bool
	}{
		{"success", likeEvent, nil, nil, nil, false},
		{"bad JSON", "{", nil, nil, nil, true},
		{"publish failure", "{", nil, publishErr, publishErr, true},
		{"Redis failure", likeEvent, storeErr, nil, storeErr, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			pub := &testPublisher{err: tc.publishErr}
			poison, err := middleware.PoisonQueueWithFilter(pub, "dlq", shouldDeadLetter)
			if err != nil {
				t.Fatal(err)
			}
			h := CountHandler{
				config: config.KafkaConsumerConfig{DedupTTL: time.Hour},
				store:  fakeStore{update: func(context.Context) error { return tc.storeErr }},
			}
			handler := poison(func(m *message.Message) ([]*message.Message, error) { return nil, h.Consumer(m) })
			msg := message.NewMessage("test", []byte(tc.payload))
			_, err = handler(msg)
			if !errors.Is(err, tc.wantErr) || (pub.msg != nil) != tc.wantDLQ {
				t.Fatalf("err=%v published=%v", err, pub.msg != nil)
			}
			if tc.wantDLQ && (pub.topic != "dlq" || string(pub.msg.Payload) != tc.payload || pub.msg.Metadata.Get("count_error_code") != "invalid_json" || pub.msg.Metadata.Get(middleware.ReasonForPoisonedKey) == "") {
				t.Fatalf("unexpected dead letter %v", pub.msg)
			}
		})
	}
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
		msg := message.NewMessage("test", []byte(likeEvent))
		msg.SetContext(ctx)
		err := h.Consumer(msg)
		if !errors.Is(err, context.Canceled) || shouldDeadLetter(err) || calls != 2 {
			t.Fatalf("calls=%d err=%v", calls, err)
		}
	})
}
