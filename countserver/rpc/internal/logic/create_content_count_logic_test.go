package logic

import (
	"reflect"
	"testing"

	"countserver/rpc/internal/svc"
	"countserver/rpc/pb"

	"github.com/zeromicro/go-zero/core/stores/redis/redistest"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

func TestCreateContentCount(t *testing.T) {
	store := redistest.CreateRedis(t)
	ctx := &svc.ServiceContext{Redis: store}
	logic := NewCreateContentCountLogic(t.Context(), ctx)
	want := map[string]string{
		"likes_count": "0", "comment_count": "0",
		"favorite_count": "0", "share_count": "0",
	}

	createAndCheck := func(id string) {
		t.Helper()
		resp, err := logic.CreateContentCount(&pb.CreateContentCountReq{ContentId: id})
		if err != nil || !resp.GetSuccess() {
			t.Fatalf("CreateContentCount: response=%v, err=%v", resp, err)
		}
		got, err := store.Hgetall(id)
		if err != nil || !reflect.DeepEqual(got, want) {
			t.Fatalf("counts=%v, want=%v, err=%v", got, want, err)
		}
	}
	createAndCheck("article-42")
	if err := store.Hset("article-42", "likes_count", "7"); err != nil {
		t.Fatal(err)
	}
	want["likes_count"] = "7"
	createAndCheck("article-42")

	want["likes_count"] = "0"
	createAndCheck("article-43")

	if err := store.Hmset("article-42", map[string]string{
		"comment_count": "3", "favorite_count": "9", "share_count": "2",
	}); err != nil {
		t.Fatal(err)
	}
	query := NewGetContentCountLogic(t.Context(), ctx)
	counts, err := query.GetContentCount(&pb.GetContentCountReq{ContentId: "article-42"})
	if err != nil || counts.GetLikesCount() != 7 || counts.GetCommentCount() != 3 ||
		counts.GetFavoriteCount() != 9 || counts.GetShareCount() != 2 {
		t.Fatalf("GetContentCount: response=%v, err=%v", counts, err)
	}

	_, err = logic.CreateContentCount(&pb.CreateContentCountReq{})
	if status.Code(err) != codes.InvalidArgument {
		t.Fatalf("empty content_id: got %v", err)
	}
}
