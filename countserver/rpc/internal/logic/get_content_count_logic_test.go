package logic

import (
	"context"
	"testing"

	"countserver/rpc/internal/svc"
	"countserver/rpc/pb"

	"github.com/zeromicro/go-zero/core/stores/redis/redistest"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

func TestGetContentCount(t *testing.T) {
	store := redistest.CreateRedis(t)
	ctx := &svc.ServiceContext{Redis: store}
	if err := store.Hmset("article-42", map[string]string{
		"likes_count": "7", "comment_count": "3", "favorite_count": "9", "share_count": "2",
	}); err != nil {
		t.Fatal(err)
	}
	query := NewGetContentCountLogic(t.Context(), ctx)
	counts, err := query.GetContentCount(&pb.GetContentCountReq{ContentId: "article-42"})
	if err != nil || counts.GetLikesCount() != 7 || counts.GetCommentCount() != 3 ||
		counts.GetFavoriteCount() != 9 || counts.GetShareCount() != 2 {
		t.Fatalf("GetContentCount: response=%v, err=%v", counts, err)
	}

	_, err = query.GetContentCount(&pb.GetContentCountReq{})
	if status.Code(err) != codes.InvalidArgument {
		t.Fatalf("empty content_id: got %v", err)
	}
}

func TestGetContentCountPartialHash(t *testing.T) {
	store := redistest.CreateRedis(t)
	query := NewGetContentCountLogic(t.Context(), &svc.ServiceContext{Redis: store})
	req := &pb.GetContentCountReq{ContentId: "article-1"}
	if err := store.Hset(req.ContentId, "likes_count", "5"); err != nil {
		t.Fatal(err)
	}
	counts, err := query.GetContentCount(req)
	if err != nil || counts.GetLikesCount() != 5 || counts.GetShareCount() != 0 {
		t.Fatalf("response=%v err=%v", counts, err)
	}
	if err := store.Hset(req.ContentId, "likes_count", "-1"); err != nil {
		t.Fatal(err)
	}
	if _, err := query.GetContentCount(req); status.Code(err) != codes.Internal {
		t.Fatalf("invalid count: got %v", err)
	}
}

func TestGetContentCountCanceled(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	query := NewGetContentCountLogic(ctx, &svc.ServiceContext{})
	_, err := query.GetContentCount(&pb.GetContentCountReq{ContentId: "article-1"})
	if status.Code(err) != codes.Canceled {
		t.Fatalf("canceled query: got %v", err)
	}
}
