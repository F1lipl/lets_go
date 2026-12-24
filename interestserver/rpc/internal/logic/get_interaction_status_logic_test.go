package logic

import (
	"context"
	"database/sql/driver"
	"errors"
	"fmt"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"interestserver/rpc/internal/model"
	"interestserver/rpc/internal/svc"
	"interestserver/rpc/pb"

	"github.com/alicebob/miniredis/v2"
	"github.com/google/uuid"
	"github.com/zeromicro/go-zero/core/stores/redis"
	"github.com/zeromicro/go-zero/core/syncx"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

type interactionReader struct {
	model.UserContentInteractionModel
	find func(string, string) (*model.UserContentInteraction, error)
}

func (m interactionReader) FindOneByUserIdContentId(_ context.Context, user, content string) (*model.UserContentInteraction, error) {
	return m.find(user, content)
}

func newStatusTest(t *testing.T, find func(string, string) (*model.UserContentInteraction, error)) (*GetInteractionStatusLogic, *miniredis.Miniredis) {
	t.Helper()
	cache := miniredis.RunT(t)
	return NewGetInteractionStatusLogic(t.Context(), &svc.ServiceContext{
		Redis:            redis.New(cache.Addr()),
		SingleFlight:     syncx.NewSingleFlight(),
		InteractionModel: interactionReader{find: find},
	}), cache
}

func TestStatusCacheFill(t *testing.T) {
	user, post := uuid.New(), uuid.New()
	key := "interest:{" + user.String() + "}:status"
	req := &pb.GetInteractionStatusReq{UserId: strings.ToUpper(user.String()), ContentId: post.String()}
	calls := 0
	l, cache := newStatusTest(t, func(u, p string) (*model.UserContentInteraction, error) {
		calls++
		if u != string(user[:]) || p != string(post[:]) {
			t.Fatal("expected binary UUIDs")
		}
		if calls == 1 {
			return nil, driver.ErrBadConn
		}
		return &model.UserContentInteraction{IsLiked: 1, IsFavorited: 1}, nil
	})
	cache.HSet(key, post.String(), "bad")
	for range 2 {
		got, err := l.GetInteractionStatus(req)
		if err != nil || !got.GetIsLiked() || !got.GetIsFavorited() {
			t.Fatalf("got %v, err=%v", got, err)
		}
	}
	if calls != 2 || cache.HGet(key, post.String()) != "3" || cache.TTL(key) != interactionCacheTTL {
		t.Fatalf("unexpected cache fill: calls=%d value=%q ttl=%v", calls, cache.HGet(key, post.String()), cache.TTL(key))
	}
}

func TestStatusMissingAndExpired(t *testing.T) {
	calls := 0
	l, cache := newStatusTest(t, func(_, _ string) (*model.UserContentInteraction, error) {
		calls++
		return nil, fmt.Errorf("query: %w", model.ErrNotFound)
	})
	req := &pb.GetInteractionStatusReq{UserId: uuid.NewString(), ContentId: uuid.NewString()}
	key := "interest:{" + req.UserId + "}:status"
	for range 2 {
		got, err := l.GetInteractionStatus(req)
		if err != nil || got == nil || got.IsLiked || got.IsFavorited {
			t.Fatalf("got %v, err=%v", got, err)
		}
	}
	if calls != 1 || cache.HGet(key, req.ContentId) != "0" {
		t.Fatalf("missing relationship was not cached, calls=%d", calls)
	}
	cache.FastForward(time.Minute)
	req.ContentId = uuid.NewString()
	if _, err := l.GetInteractionStatus(req); err != nil {
		t.Fatal(err)
	}
	cache.FastForward(interactionCacheTTL - time.Minute)
	if cache.Exists(key) {
		t.Fatal("adding another field extended the hash lifetime")
	}
}

func TestStatusCacheUnavailable(t *testing.T) {
	l, cache := newStatusTest(t, func(_, _ string) (*model.UserContentInteraction, error) {
		return &model.UserContentInteraction{IsFavorited: 1}, nil
	})
	cache.SetError("ERR unavailable")
	got, err := l.GetInteractionStatus(&pb.GetInteractionStatusReq{UserId: uuid.NewString(), ContentId: uuid.NewString()})
	if err != nil || got.GetIsLiked() || !got.GetIsFavorited() {
		t.Fatalf("got %v, err=%v", got, err)
	}
}

func TestStatusErrors(t *testing.T) {
	calls := 0
	l, cache := newStatusTest(t, func(_, _ string) (*model.UserContentInteraction, error) {
		calls++
		return nil, errors.New("query failed")
	})
	user := uuid.NewString()
	for _, req := range []*pb.GetInteractionStatusReq{nil, {UserId: user, ContentId: "bad"}, {UserId: uuid.Nil.String(), ContentId: uuid.NewString()}} {
		if _, err := l.GetInteractionStatus(req); status.Code(err) != codes.InvalidArgument {
			t.Fatalf("invalid request: %v", err)
		}
	}
	_, err := l.GetInteractionStatus(&pb.GetInteractionStatusReq{UserId: user, ContentId: uuid.NewString()})
	if status.Code(err) != codes.Internal || calls != 1 || len(cache.Keys()) != 0 {
		t.Fatalf("err=%v calls=%d keys=%v", err, calls, cache.Keys())
	}
}

func TestStatusConcurrentPosts(t *testing.T) {
	user, first, second := uuid.NewString(), uuid.New(), uuid.New()
	started, release := make(chan struct{}), make(chan struct{})
	var reads atomic.Int32
	l, _ := newStatusTest(t, func(_, p string) (*model.UserContentInteraction, error) {
		if p == string(first[:]) {
			if reads.Add(1) == 1 {
				close(started)
			}
			<-release
			return &model.UserContentInteraction{IsLiked: 1}, nil
		}
		return &model.UserContentInteraction{IsFavorited: 1}, nil
	})
	query := func(post uuid.UUID, result chan<- *pb.InteractionStatus) {
		got, _ := l.GetInteractionStatus(&pb.GetInteractionStatusReq{UserId: user, ContentId: post.String()})
		result <- got
	}
	a, b := make(chan *pb.InteractionStatus, 2), make(chan *pb.InteractionStatus, 1)
	go query(first, a)
	select {
	case <-started:
	case <-time.After(2 * time.Second):
		close(release)
		t.Fatal("first query did not start")
	}
	go query(first, a)
	go query(second, b)
	select {
	case got := <-b:
		close(release)
		if got.GetIsLiked() || !got.GetIsFavorited() {
			t.Errorf("second post: %v", got)
		}
	case <-time.After(2 * time.Second):
		close(release)
		t.Fatal("second post blocked by first post")
	}
	for range 2 {
		if got := <-a; !got.GetIsLiked() || got.GetIsFavorited() {
			t.Errorf("first post: %v", got)
		}
	}
	if reads.Load() != 1 {
		t.Fatalf("first post queried %d times", reads.Load())
	}
}
