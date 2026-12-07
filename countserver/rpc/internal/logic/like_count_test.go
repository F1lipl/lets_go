package logic

import (
	"sync"
	"testing"

	"countserver/rpc/internal/svc"
	"countserver/rpc/pb"

	"github.com/alicebob/miniredis/v2"
	"github.com/zeromicro/go-zero/core/stores/redis"
	"github.com/zeromicro/go-zero/core/stores/redis/redistest"
)

func TestLikeRetries(t *testing.T) {
	store := redis.MustNewRedis(redis.RedisConf{Host: miniredis.RunT(t).Addr(), Type: "node",
		NonBlock: true, DisableIdentity: true, MaintNotifications: "disabled"})
	svcCtx := &svc.ServiceContext{Redis: store}
	add := NewIncreaseLikeCountLogic(t.Context(), svcCtx)
	remove := NewReduceLikeCountLogic(t.Context(), svcCtx)
	click := func(user string) {
		t.Helper()
		resp, err := add.IncreaseLikeCount(&pb.IncreaseLikeCountReq{ContentId: "42", UserId: user})
		if err != nil || !resp.GetSuccess() {
			t.Errorf("like: %v, %v", resp, err)
		}
	}
	check := func(want string) {
		t.Helper()
		got, err := store.Hget("42", "likes_count")
		if err != nil || got != want {
			t.Fatalf("likes_count=%q, want %q, err=%v", got, want, err)
		}
	}
	var workers sync.WaitGroup
	for range 16 {
		workers.Go(func() { click("alice") })
	}
	workers.Wait()
	check("1")
	click("bob")
	check("2")
	for range 2 {
		resp, err := remove.ReduceLikeCount(&pb.ReduceLikeCountReq{ContentId: "42", UserId: "alice"})
		if err != nil || !resp.GetSuccess() {
			t.Fatalf("unlike: %v, %v", resp, err)
		}
	}
	check("1")
	click("alice")
	check("2")
}

func TestLikeIncrementFailureClearsMarker(t *testing.T) {
	store := redistest.CreateRedis(t)
	logic := NewIncreaseLikeCountLogic(t.Context(), &svc.ServiceContext{Redis: store})
	if err := store.Hset("42", "likes_count", "invalid"); err != nil {
		t.Fatal(err)
	}
	_, err := logic.IncreaseLikeCount(&pb.IncreaseLikeCountReq{ContentId: "42", UserId: "alice"})
	if err == nil {
		t.Fatal("expected increment to fail")
	}
	if found, err := store.Hexists("42", "like:user:alice"); err != nil || found {
		t.Fatalf("like marker exists=%v, err=%v", found, err)
	}
}
