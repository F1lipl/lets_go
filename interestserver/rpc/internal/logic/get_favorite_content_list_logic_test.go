package logic

import (
	"context"
	"database/sql/driver"
	"math"
	"testing"
	"time"

	"interestserver/rpc/internal/model"
	"interestserver/rpc/internal/svc"
	"interestserver/rpc/pb"

	"github.com/google/uuid"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

type favoriteListReader struct {
	model.UserContentInteractionModel
	find func(string, uint64, uint32) ([]model.InteractionItem, error)
}

func (r favoriteListReader) FindFavoriteListByUserID(_ context.Context, user string, cursor uint64, size uint32) ([]model.InteractionItem, error) {
	return r.find(user, cursor, size)
}

func TestFavoriteListPagination(t *testing.T) {
	user := uuid.NewString()
	first, second := uuid.NewString(), uuid.NewString()
	const at = 1735000000123456
	calls := 0
	reader := favoriteListReader{find: func(id string, cursor uint64, limit uint32) ([]model.InteractionItem, error) {
		calls++
		if id != user || limit != 2 {
			t.Fatalf("user=%s limit=%d", id, limit)
		}
		if calls == 1 {
			return nil, driver.ErrBadConn
		}
		items := []model.InteractionItem{
			{ContentId: first, CreatedAt: time.UnixMicro(at)},
			{ContentId: second, CreatedAt: time.UnixMicro(at - 1)},
		}
		switch cursor {
		case 0:
			return items, nil
		case at:
			return items[1:], nil
		default:
			t.Fatalf("unexpected cursor %d", cursor)
			return nil, nil
		}
	}}
	l := NewGetFavoriteContentListLogic(t.Context(), &svc.ServiceContext{InteractionModel: reader})
	req := &pb.GetInteractionListReq{UserId: user, PageSize: 1}
	page, err := l.GetFavoriteContentList(req)
	if err != nil || len(page.GetItems()) != 1 || !page.HasMore || page.NextCursor != at ||
		page.Items[0].ContentId != first || page.Items[0].CreatedAt != at {
		t.Fatalf("first page=%v err=%v", page, err)
	}
	req.Cursor = page.NextCursor
	page, err = l.GetFavoriteContentList(req)
	if err != nil || len(page.GetItems()) != 1 || page.HasMore || page.NextCursor != 0 ||
		page.Items[0].ContentId != second || page.Items[0].CreatedAt != at-1 || calls != 3 {
		t.Fatalf("last page=%v err=%v calls=%d", page, err, calls)
	}
}

func TestFavoriteListDefaultsAndValidation(t *testing.T) {
	user := uuid.NewString()
	calls := 0
	reader := favoriteListReader{find: func(_ string, cursor uint64, limit uint32) ([]model.InteractionItem, error) {
		calls++
		if limit != 21 || cursor != 0 {
			t.Fatalf("unexpected limit=%d cursor=%d", limit, cursor)
		}
		return nil, nil
	}}
	l := NewGetFavoriteContentListLogic(t.Context(), &svc.ServiceContext{InteractionModel: reader})
	page, err := l.GetFavoriteContentList(&pb.GetInteractionListReq{UserId: user})
	if err != nil || page == nil || len(page.Items) != 0 || page.HasMore || page.NextCursor != 0 {
		t.Fatalf("empty page=%v err=%v", page, err)
	}
	for _, req := range []*pb.GetInteractionListReq{
		nil, {UserId: "bad"}, {UserId: user, PageSize: 101}, {UserId: user, Cursor: math.MaxUint64},
	} {
		if _, err := l.GetFavoriteContentList(req); status.Code(err) != codes.InvalidArgument {
			t.Errorf("request=%v err=%v", req, err)
		}
	}
	if calls != 1 {
		t.Fatalf("unexpected query count %d", calls)
	}
}
