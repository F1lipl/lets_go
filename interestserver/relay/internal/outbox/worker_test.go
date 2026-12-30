package outbox

import (
	"errors"
	"slices"
	"testing"
	"testing/synctest"
	"time"

	"interestserver/relay/internal/model"

	"github.com/ThreeDotsLabs/watermill/message"
)

func TestShardOrderAndParallelism(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s := &memoryStore{rows: []model.Row{row(1, "A"), row(2, "A"), row(3, "B")}}
		release := make(chan struct{})
		var calls []string
		var bDone bool
		h := testHandler(s, func(_ string, m *message.Message) error {
			if m.UUID == "e3" {
				bDone = true
				return nil
			}
			calls = append(calls, m.UUID)
			if m.UUID == "e1" && len(calls) == 1 {
				<-release
				return errors.New("retry e1")
			}
			return nil
		})
		cancel, done := startTest(t, h)
		if !bDone || !slices.Equal(calls, []string{"e1"}) {
			t.Fatalf("other shard blocked or e2 overtook e1: %v", calls)
		}
		close(release)
		time.Sleep(2 * time.Second)
		synctest.Wait()
		cancel()
		if err := <-done; err != nil || !slices.Equal(calls, []string{"e1", "e1", "e2"}) || len(s.rows) > 0 {
			t.Fatalf("err=%v calls=%v", err, calls)
		}
	})
}

func TestFailureBlocksFollowingMessagesAndRestartRecovers(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s := &memoryStore{rows: []model.Row{row(1, "A"), row(2, "A")}}
		failed := errors.New("publish failed")
		calls := 0
		h := testHandler(s, func(_ string, m *message.Message) error {
			if m.UUID != "e1" {
				t.Error("e2 overtook e1")
			}
			calls++
			return failed
		})
		if err := h.Run(t.Context()); !errors.Is(err, failed) || calls != 4 || len(s.writes) != 0 {
			t.Fatalf("err=%v calls=%d", err, calls)
		}
		h = testHandler(s, func(_ string, m *message.Message) error { return nil })
		cancel, done := startTest(t, h)
		cancel()
		if err := <-done; err != nil || len(s.rows) != 0 {
			t.Fatal("pending rows not recovered", err)
		}
	})
}

func TestConfirmationRetryDoesNotRepublish(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s := &memoryStore{rows: []model.Row{row(1, "A"), row(2, "A")}, failWrites: 1}
		calls := 0
		h := testHandler(s, func(_ string, m *message.Message) error { calls++; return nil })
		cancel, done := startTest(t, h)
		time.Sleep(2 * time.Second)
		synctest.Wait()
		cancel()
		if err := <-done; err != nil || calls != 2 || len(s.writes) != 2 || !slices.Equal(s.writes[0], s.writes[1]) || len(s.rows) != 0 {
			t.Fatalf("err=%v publishes=%d writes=%v", err, calls, s.writes)
		}
	})
}

func TestConfirmationFailureUnblocksFullQueues(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s := &memoryStore{failWrites: 4}
		for i := uint64(1); i <= 20; i++ {
			s.rows = append(s.rows, row(i, "A"))
		}
		h := testHandler(s, func(_ string, _ *message.Message) error { return nil })
		err := h.Run(t.Context())
		if err == nil || len(s.rows) != 20 || len(s.writes) != 4 {
			t.Fatalf("err=%v pending=%d writes=%v", err, len(s.rows), s.writes)
		}
	})
}

func TestStopWithFullQueue(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s := &memoryStore{}
		for i := uint64(1); i < 10; i++ {
			s.rows = append(s.rows, row(i, "A"))
		}
		release := make(chan struct{})
		h := testHandler(s, func(_ string, m *message.Message) error { <-release; return nil })
		cancel, done := startTest(t, h)
		cancel()
		synctest.Wait()
		close(release)
		if err := <-done; err != nil || len(s.rows) != 6 {
			t.Fatalf("err=%v remaining=%d", err, len(s.rows))
		}
	})
}
