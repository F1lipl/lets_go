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

	"github.com/segmentio/kafka-go"
	"github.com/zeromicro/go-zero/core/stores/redis/redistest"
)

type retryReader struct {
	fetches   int
	commits   int
	closed    bool
	value     []byte
	commitErr error
}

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

func (r *retryReader) Close() error {
	r.closed = true
	return nil
}

func (r *retryReader) FetchMessage(context.Context) (kafka.Message, error) {
	r.fetches++
	switch r.fetches {
	case 1:
		return kafka.Message{}, kafka.LeaderNotAvailable
	case 2:
		if r.value == nil {
			r.value = []byte(likeEvent)
		}
		return kafka.Message{Offset: 42, Value: r.value}, nil
	default:
		return kafka.Message{}, io.EOF
	}
}

func (r *retryReader) CommitMessages(_ context.Context, msgs ...kafka.Message) error {
	r.commits++
	if r.commitErr != nil {
		return r.commitErr
	}
	if r.commits == 1 {
		return kafka.RequestTimedOut
	}
	return nil
}

func TestConsumerRetriesEachStage(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		reader := &retryReader{}
		calls := 0
		k := KafkaConsumer{store: fakeStore{update: func(context.Context) error {
			calls++
			if reader.fetches != 2 || reader.commits != 0 {
				t.Fatal("unexpected message or premature commit")
			}
			if calls == 1 {
				// A retry must not decode the message again.
				reader.value[0] = '!'
				return context.DeadlineExceeded
			}
			return nil
		}}}
		err := k.consume(t.Context(), t.Context(), reader)
		if !errors.Is(err, io.EOF) || reader.fetches != 3 || calls != 2 || reader.commits != 2 {
			t.Fatalf("reader=%+v calls=%d err=%v", reader, calls, err)
		}
	})
}

func TestRetrySurvivesLongOutage(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		start := time.Now()
		previous := start
		err := retry(t.Context(), "fetch", retryKafka, func() error {
			if delay := time.Since(previous); delay > 30*time.Second {
				t.Fatalf("retry delay exceeded 30s: %s", delay)
			}
			previous = time.Now()
			if time.Since(start) < 16*time.Minute {
				return kafka.RequestTimedOut
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	})
}

func TestConsumerStopsDuringRetry(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		ctx, cancel := context.WithCancel(t.Context())
		reader := &retryReader{fetches: 1}
		done := make(chan error, 1)
		go func() {
			k := KafkaConsumer{store: fakeStore{update: func(context.Context) error {
				return context.DeadlineExceeded
			}}}
			done <- k.consume(ctx, t.Context(), reader)
		}()
		synctest.Wait()
		cancel()
		if err := <-done; !errors.Is(err, context.Canceled) || reader.commits != 0 || reader.fetches != 2 {
			t.Fatalf("reader=%+v err=%v", reader, err)
		}
	})
}

type idleReader struct{ retryReader }

func (r *idleReader) FetchMessage(ctx context.Context) (kafka.Message, error) {
	<-ctx.Done()
	return kafka.Message{}, ctx.Err()
}

func TestConsumerStopsWhileIdle(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		ctx, cancel := context.WithCancel(t.Context())
		done := make(chan error, 1)
		go func() {
			done <- (&KafkaConsumer{}).consume(ctx, t.Context(), &idleReader{})
		}()
		synctest.Wait()
		cancel()
		if err := <-done; !errors.Is(err, context.Canceled) {
			t.Fatalf("expected cancellation, got %v", err)
		}
	})
}

func TestShutdownCommitsInFlightMessage(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	reader := &retryReader{fetches: 1, commits: 1}
	k := KafkaConsumer{store: fakeStore{update: func(work context.Context) error {
		cancel()
		return work.Err()
	}}}
	err := k.consume(ctx, t.Context(), reader)
	if !errors.Is(err, context.Canceled) || reader.commits != 2 || reader.fetches != 2 {
		t.Fatalf("reader=%+v err=%v", reader, err)
	}
}

func TestShutdownDeadlineCancelsWork(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		fetch, stopFetch := context.WithCancel(t.Context())
		work, stopWork := context.WithCancel(t.Context())
		k := &KafkaConsumer{stopFetch: stopFetch, stopWork: stopWork, done: make(chan struct{})}
		reader := &retryReader{fetches: 1}
		go func() {
			defer close(k.done)
			k.store = fakeStore{update: func(ctx context.Context) error {
				<-ctx.Done()
				return ctx.Err()
			}}
			k.consume(fetch, work, reader)
		}()
		synctest.Wait()
		deadline, cancel := context.WithTimeout(t.Context(), time.Second)
		defer cancel()
		if err := k.Stop(deadline); !errors.Is(err, context.DeadlineExceeded) {
			t.Fatalf("expected shutdown deadline, got %v", err)
		}
		<-k.done
		if reader.commits != 0 {
			t.Fatal("unfinished message committed")
		}
	})
}

func TestRestartAndStop(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s := &svc.ServiceContext{}
		s.Config.KafkaConsumer = config.KafkaConsumerConfig{
			Brokers: []string{"localhost:9092"}, Topic: "counts", Group: "countserver", DedupTTL: time.Hour,
		}
		k := NewKafkaConsumer(s)
		first := &retryReader{fetches: 2}
		second := &idleReader{}
		opened := make(chan struct{})
		k.openReader = func() messageReader {
			if !first.closed {
				return first
			}
			close(opened)
			return second
		}
		if err := k.Start(t.Context()); err != nil {
			t.Fatal(err)
		}
		<-opened
		ctx, cancel := context.WithTimeout(t.Context(), time.Second)
		defer cancel()
		if err := k.Stop(ctx); err != nil || !second.closed {
			t.Fatalf("stop: %v, closed=%v", err, second.closed)
		}
	})
}

func TestMalformedEventSavedOnce(t *testing.T) {
	s := &svc.ServiceContext{Redis: redistest.CreateRedis(t)}
	s.Config.KafkaConsumer.Group = "counts"
	k := NewKafkaConsumer(s)
	msg := &kafka.Message{Topic: "events", Partition: 2, Offset: 42, Value: []byte("bad json")}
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
	k := NewKafkaConsumer(s)
	unlike := `{"event_id":"b","content_id":"42","count_type":"likes_count","delta":-1}`
	for i, payload := range []string{likeEvent, likeEvent, unlike, likeEvent, unlike} {
		msg := &kafka.Message{Offset: int64(i), Value: []byte(payload)}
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
			msg := &kafka.Message{Topic: "events", Value: []byte(likeEvent)}
			if initial == "0" {
				msg.Value = []byte(`{"event_id":"a","content_id":"42","count_type":"likes_count","delta":-1}`)
			}
			if err := NewKafkaConsumer(s).HandleMessage(t.Context(), msg); err != nil {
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

func TestFailedRecordMustBeSavedBeforeCommit(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		reader := &retryReader{fetches: 1, value: []byte("bad json")}
		failure := errors.New("invalid failure store")
		saves := 0
		k := KafkaConsumer{openReader: func() messageReader { return reader }, store: fakeStore{save: func() error {
			saves++
			if saves == 1 {
				return io.EOF
			}
			return failure
		}}}
		err := k.run(t.Context(), t.Context())
		if !errors.Is(err, failure) || saves != 2 || reader.commits != 0 || reader.fetches != 2 || !reader.closed {
			t.Fatalf("reader=%+v saves=%d err=%v", reader, saves, err)
		}
	})
}

func TestPermanentCommitErrorStopsReader(t *testing.T) {
	reader := &retryReader{fetches: 1, commitErr: kafka.InvalidGroupId}
	k := KafkaConsumer{openReader: func() messageReader { return reader }, store: fakeStore{
		update: func(context.Context) error { return nil },
	}}
	err := k.run(t.Context(), t.Context())
	if !errors.Is(err, kafka.InvalidGroupId) || reader.commits != 1 || reader.fetches != 2 || !reader.closed {
		t.Fatalf("reader=%+v err=%v", reader, err)
	}
}
