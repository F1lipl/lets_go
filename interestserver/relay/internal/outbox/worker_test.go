package outbox

import (
	"context"
	"errors"
	"reflect"
	"sync"
	"testing"
	"time"

	"github.com/ThreeDotsLabs/watermill/message"
)

func testMessage(post, id string) *message.Message {
	msg := message.NewMessage(id, nil)
	msg.Metadata.Set("content_id", post)
	return msg
}

func TestShardOrderAndParallelism(t *testing.T) {
	release := make(chan struct{})
	started := make(chan struct{})
	var order []string
	p := newWorkerPool(2, 4, "counts", testPublisher(func(_ string, m *message.Message) error {
		if m.UUID == "A1" {
			close(started)
			<-release
		}
		if m.Metadata.Get("content_id") == "A" {
			order = append(order, m.UUID)
		}
		return nil
	}))
	defer p.Stop()
	unblock := sync.OnceFunc(func() { close(release) })
	defer unblock()
	ctx, cancel := context.WithTimeout(t.Context(), 3*time.Second)
	defer cancel()
	submit := func(post, id string) <-chan error {
		done, err := p.Submit(ctx, testMessage(post, id))
		if err != nil {
			t.Fatal(err)
		}
		return done
	}
	a1 := submit("A", "A1")
	select {
	case <-started:
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}
	a2 := submit("A", "A2")
	b1 := submit("B", "B1")
	select {
	case err := <-b1:
		if err != nil {
			t.Fatal(err)
		}
	case <-ctx.Done():
		t.Fatal("B1 blocked by A1")
	}
	unblock()
	if <-a1 != nil || <-a2 != nil {
		t.Fatal("publish failed")
	}
	if !reflect.DeepEqual(order, []string{"A1", "A2"}) {
		t.Fatal(order)
	}
}

func TestFailureBlocksFollowingMessages(t *testing.T) {
	failed := errors.New("A1 failed")
	release := make(chan struct{})
	calls := 0
	p := newWorkerPool(1, 2, "counts", testPublisher(func(_ string, m *message.Message) error {
		calls++
		<-release
		return failed
	}))
	a1, e1 := p.Submit(t.Context(), testMessage("A", "A1"))
	a2, e2 := p.Submit(t.Context(), testMessage("A", "A2"))
	close(release)
	if err := p.Stop(); !errors.Is(err, failed) {
		t.Fatal(err)
	}
	if e1 != nil || e2 != nil || !errors.Is(<-a1, failed) || !errors.Is(<-a2, failed) || calls != 1 {
		t.Fatal("expected one attempt and two failed receipts")
	}
}

func TestStopWithFullQueue(t *testing.T) {
	started, release := make(chan struct{}), make(chan struct{})
	p := newWorkerPool(1, 1, "counts", testPublisher(func(_ string, m *message.Message) error {
		if m.UUID == "A1" {
			close(started)
			<-release
		}
		return nil
	}))
	defer p.Stop()
	unblock := sync.OnceFunc(func() { close(release) })
	defer unblock()
	ctx, cancel := context.WithTimeout(t.Context(), 3*time.Second)
	defer cancel()
	d1, err := p.Submit(ctx, testMessage("A", "A1"))
	if err != nil {
		t.Fatal(err)
	}
	select {
	case <-started:
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}
	d2, err := p.Submit(ctx, testMessage("A", "A2"))
	if err != nil {
		t.Fatal(err)
	}
	timed, stop := context.WithTimeout(ctx, time.Millisecond)
	defer stop()
	if _, err := p.Submit(timed, testMessage("A", "A3")); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatal(err)
	}
	outcome := make(chan error, 1)
	go func() {
		_, err := p.Submit(ctx, testMessage("A", "A4"))
		outcome <- err
	}()
	stopped := make(chan error, 2)
	for range 2 {
		go func() { stopped <- p.Stop() }()
	}
	if err := <-outcome; !errors.Is(err, ErrStopped) {
		t.Fatal(err)
	}
	unblock()
	for range 2 {
		select {
		case err := <-stopped:
			if err != nil {
				t.Fatal(err)
			}
		case <-ctx.Done():
			t.Fatal(ctx.Err())
		}
	}
	if <-d1 != nil || <-d2 != nil {
		t.Fatal("lost accepted job")
	}
	if _, err := p.Submit(ctx, testMessage("A", "A5")); !errors.Is(err, ErrStopped) {
		t.Fatal(err)
	}
}
