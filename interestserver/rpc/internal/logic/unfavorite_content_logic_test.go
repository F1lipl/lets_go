package logic

import (
	"context"
	"database/sql/driver"
	"testing"

	"interestserver/rpc/internal/model"
	"interestserver/rpc/internal/svc"
	"interestserver/rpc/pb"

	"github.com/google/uuid"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

type unfavoriteWriter struct {
	model.UserContentInteractionModel
	err error
}

func (w unfavoriteWriter) CancelFavored(context.Context, string, string) (bool, error) {
	return false, w.err
}

func TestUnfavoriteUnchangedAndErrors(t *testing.T) {
	req := &pb.InteractionReq{UserId: uuid.NewString(), ContentId: uuid.NewString()}
	for _, tc := range []struct {
		err  error
		code codes.Code
	}{
		{nil, codes.OK},
		{context.DeadlineExceeded, codes.DeadlineExceeded},
		{context.Canceled, codes.Canceled},
		{driver.ErrBadConn, codes.Internal},
	} {
		// 未发生变更时不应访问 Redis。
		sc := &svc.ServiceContext{InteractionModel: unfavoriteWriter{err: tc.err}}
		resp, err := NewUnfavoriteContentLogic(t.Context(), sc).UnfavoriteContent(req)
		if status.Code(err) != tc.code || resp.GetChanged() || resp.GetSuccess() != (tc.err == nil) {
			t.Errorf("model error=%v resp=%v err=%v", tc.err, resp, err)
		}
	}
}
