package logic

import (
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
