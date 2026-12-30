package logic

import (
	"context"
	"database/sql/driver"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"interestserver/rpc/internal/model"
	"interestserver/rpc/internal/svc"
	"interestserver/rpc/pb"

	"github.com/alicebob/miniredis/v2"
	"github.com/google/uuid"
	"github.com/zeromicro/go-zero/core/stores/redis"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

type batchReader struct {
	model.UserContentInteractionModel
	find func(string, []string) ([]model.InteractionStatusRow, error)
}

func (m batchReader) FindInteractionStatuses(_ context.Context, user string, ids []string) ([]model.InteractionStatusRow, error) {
	return m.find(user, ids)
}

func newBatchTest(t *testing.T, find func(string, []string) ([]model.InteractionStatusRow, error)) (*BatchGetInteractionStatusLogic, *miniredis.Miniredis) {
	t.Helper()
	cache := miniredis.RunT(t)
	return NewBatchGetInteractionStatusLogic(t.Context(), &svc.ServiceContext{
		Redis: redis.New(cache.Addr()), InteractionModel: batchReader{find: find},
	}), cache
}

func TestBatchMixedCacheAndMissing(t *testing.T) {
	user, liked, both, missing := uuid.NewString(), uuid.NewString(), uuid.NewString(), uuid.NewString()
	fav := "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa"
	alias := strings.ToUpper(fav)
	key := "interest:{" + user + "}:status"
	calls := 0
	l, cache := newBatchTest(t, func(u string, ids []string) ([]model.InteractionStatusRow, error) {
		calls++
		if u != user || !slices.Equal(ids, []string{fav, missing, both}) {
			t.Fatalf("user=%s ids=%v", u, ids)
		}
		return []model.InteractionStatusRow{{ContentID: both, IsLiked: 1, IsFavorited: 1}, {ContentID: fav, IsFavorited: 1}}, nil
	})
	cache.HSet(key, liked, "1")
	cache.HSet(key, fav, "bad")
	cache.SetTTL(key, time.Minute)
	req := &pb.BatchGetInteractionStatusReq{UserId: strings.ToUpper(user), ContentIds: []string{liked, alias, missing, both, fav, missing}}
	for range 2 {
		got, err := l.BatchGetInteractionStatus(req)
		if err != nil || len(got.GetStatuses()) != 5 {
			t.Fatalf("got=%v err=%v", got, err)
		}
		for id, flag := range map[string]uint8{liked: 1, alias: 2, fav: 2, both: 3, missing: 0} {
			s := got.Statuses[id]
			if s == nil || s.IsLiked != (flag&1 != 0) || s.IsFavorited != (flag&2 != 0) {
				t.Errorf("id=%s state=%v", id, s)
			}
		}
	}
	if calls != 1 || cache.HGet(key, missing) != "0" || cache.HGet(key, fav) != "2" || cache.TTL(key) != time.Minute {
		t.Fatalf("calls=%d ttl=%v", calls, cache.TTL(key))
	}
}

func TestBatchUnavailableCacheAndTransientDBError(t *testing.T) {
	first, second := uuid.NewString(), uuid.NewString()
	calls := 0
	l, cache := newBatchTest(t, func(_ string, ids []string) ([]model.InteractionStatusRow, error) {
		calls++
		if !slices.Equal(ids, []string{first, second}) {
			t.Fatal(ids)
		}
		if calls == 1 {
			return nil, driver.ErrBadConn
		}
		return []model.InteractionStatusRow{{ContentID: second, IsLiked: 1}}, nil
	})
	cache.SetError("ERR unavailable")
	got, err := l.BatchGetInteractionStatus(&pb.BatchGetInteractionStatusReq{UserId: uuid.NewString(), ContentIds: []string{first, second}})
	if err != nil || calls != 2 || got.Statuses[first] == nil || !got.Statuses[second].GetIsLiked() {
		t.Fatalf("calls=%d got=%v err=%v", calls, got, err)
	}
}

func TestBatchCacheConcurrentFill(t *testing.T) {
	user, first, second := uuid.NewString(), uuid.NewString(), uuid.NewString()
	key := "interest:{" + user + "}:status"
	var cache *miniredis.Miniredis
	l, cache := newBatchTest(t, func(_ string, _ []string) ([]model.InteractionStatusRow, error) {
		cache.HSet(key, first, "3")
		return nil, nil
	})
	_, err := l.BatchGetInteractionStatus(&pb.BatchGetInteractionStatusReq{UserId: user, ContentIds: []string{first, second}})
	if err != nil || cache.HGet(key, first) != "3" || cache.HGet(key, second) != "0" || cache.TTL(key) != interactionCacheTTL {
		t.Fatalf("unexpected fill: %v", err)
	}
}

func TestBatchSizeLimit(t *testing.T) {
	ids := make([]string, 101)
	for i := range ids {
		ids[i] = uuid.NewString()
	}
	calls := 0
	l, _ := newBatchTest(t, func(_ string, fields []string) ([]model.InteractionStatusRow, error) {
		calls++
		if !slices.Equal(fields, ids[:100]) {
			t.Fatalf("queried %d items", len(fields))
		}
		return nil, nil
	})
	req := &pb.BatchGetInteractionStatusReq{UserId: uuid.NewString(), ContentIds: ids}
	if _, err := l.BatchGetInteractionStatus(req); status.Code(err) != codes.InvalidArgument {
		t.Fatal(err)
	}
	req.ContentIds = ids[:100]
	for range 2 {
		got, err := l.BatchGetInteractionStatus(req)
		if err != nil || len(got.GetStatuses()) != 100 {
			t.Fatalf("size=%d err=%v", len(got.GetStatuses()), err)
		}
	}
	if calls != 1 {
		t.Fatalf("queries=%d", calls)
	}
}

func TestBatchErrors(t *testing.T) {
	calls := 0
	l, cache := newBatchTest(t, func(_ string, _ []string) ([]model.InteractionStatusRow, error) {
		calls++
		return nil, errors.New("query failed")
	})
	user, post := uuid.NewString(), uuid.NewString()
	for _, req := range []*pb.BatchGetInteractionStatusReq{
		nil, {UserId: user}, {UserId: uuid.Nil.String(), ContentIds: []string{post}},
		{UserId: user, ContentIds: []string{post, "bad"}}, {UserId: user, ContentIds: []string{uuid.Nil.String()}},
	} {
		if _, err := l.BatchGetInteractionStatus(req); status.Code(err) != codes.InvalidArgument {
			t.Fatal(err)
		}
	}
	req := &pb.BatchGetInteractionStatusReq{UserId: user, ContentIds: []string{post}}
	if got, err := l.BatchGetInteractionStatus(req); got != nil || status.Code(err) != codes.Internal || calls != 1 || len(cache.Keys()) != 0 {
		t.Fatalf("got=%v err=%v calls=%d", got, err, calls)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := NewBatchGetInteractionStatusLogic(ctx, l.svcCtx).BatchGetInteractionStatus(req); status.Code(err) != codes.Canceled {
		t.Fatal(err)
	}
}
