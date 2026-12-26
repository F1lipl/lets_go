package logic

import (
	"context"
	"database/sql/driver"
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

type favoriteWriter struct {
	model.UserContentInteractionModel
	write func(string, string) (bool, error)
}

func (m favoriteWriter) Favorite(_ context.Context, userID, contentID string) (bool, error) {
	return m.write(userID, contentID)
}

func TestFavoriteContent(t *testing.T) {
	cache := miniredis.RunT(t)
	user, post := uuid.NewString(), uuid.NewString()
	key := "interest:{" + user + "}:status"
	cache.HSet(key, post, "1", "other", "2")
	calls := 0
	l := NewFavoriteContentLogic(t.Context(), &svc.ServiceContext{
		Redis: redis.New(cache.Addr()),
		InteractionModel: favoriteWriter{write: func(u, p string) (bool, error) {
			calls++
			if u != user || p != post {
				t.Fatal("expected canonical UUIDs")
			}
			return calls == 1, nil
		}},
	})
	req := &pb.InteractionReq{UserId: strings.ToUpper(user), ContentId: strings.ToUpper(post)}
	resp, err := l.FavoriteContent(req)
	if err != nil || !resp.GetSuccess() || !resp.GetChanged() || cache.HGet(key, post) != "" {
		t.Fatalf("favorite: resp=%v err=%v cache=%q", resp, err, cache.HGet(key, post))
	}
	cache.HSet(key, post, "1") // 模拟旧查询在首次删除后回填。
	resp, err = l.FavoriteContent(req)
	if err != nil || !resp.GetSuccess() || resp.GetChanged() || cache.HGet(key, post) != "1" {
		t.Fatalf("duplicate: resp=%v err=%v cache=%q", resp, err, cache.HGet(key, post))
	}
	deadline := time.Now().Add(3 * time.Second)
	for cache.HGet(key, post) != "" && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	if cache.HGet(key, post) != "" || cache.HGet(key, "other") != "2" {
		t.Fatal("delayed deletion should only remove the target field")
	}
}

func TestFavoriteContentErrors(t *testing.T) {
	calls := 0
	l := NewFavoriteContentLogic(t.Context(), &svc.ServiceContext{
		InteractionModel: favoriteWriter{write: func(_, _ string) (bool, error) {
			calls++
			return false, driver.ErrBadConn
		}},
	})
	user := uuid.NewString()
	for _, req := range []*pb.InteractionReq{nil, {UserId: user, ContentId: "bad"}, {UserId: user, ContentId: uuid.Nil.String()}} {
		if _, err := l.FavoriteContent(req); status.Code(err) != codes.InvalidArgument {
			t.Fatalf("invalid request: %v", err)
		}
	}
	_, err := l.FavoriteContent(&pb.InteractionReq{UserId: user, ContentId: uuid.NewString()})
	if status.Code(err) != codes.Internal || calls != 1 {
		t.Fatalf("err=%v calls=%d", err, calls)
	}
}
