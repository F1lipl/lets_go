package logic

import (
	"context"
	"errors"
	"time"

	"interestserver/rpc/internal/model"
	"interestserver/rpc/internal/retry"
	"interestserver/rpc/pb"

	"github.com/google/uuid"
	"github.com/zeromicro/go-zero/core/logx"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

func interactionListPage(
	parent context.Context,
	in *pb.GetInteractionListReq,
	kind string,
	find func(context.Context, string, uint64, uint32) ([]model.InteractionItem, error),
) (*pb.GetInteractionListResp, error) {
	userID, err := uuid.Parse(in.GetUserId())
	if err != nil || userID == uuid.Nil {
		return nil, status.Error(codes.InvalidArgument, "invalid user_id")
	}
	cursor := in.GetCursor()
	if cursor > uint64(time.Date(9999, 12, 31, 23, 59, 59, 999999000, time.UTC).UnixMicro()) {
		return nil, status.Error(codes.InvalidArgument, "invalid cursor")
	}
	size := in.GetPageSize()
	if size == 0 {
		size = 20
	}
	if size > 100 {
		return nil, status.Error(codes.InvalidArgument, "page_size must not exceed 100")
	}

	ctx, cancel := context.WithTimeout(parent, interactionTimeout)
	defer cancel()
	items, err := retry.Do(ctx, retry.MySQLReadPolicy(), func() ([]model.InteractionItem, error) {
		return find(ctx, userID.String(), cursor, size+1)
	})
	if err != nil {
		if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
			return nil, status.FromContextError(err).Err()
		}
		logx.WithContext(parent).Errorf("query %s list: %v", kind, err)
		return nil, status.Errorf(codes.Internal, "failed to query %s list", kind)
	}

	hasMore := len(items) > int(size)

	var nextCursor uint64
	if hasMore {
		items = items[:size]
		nextCursor = uint64(items[len(items)-1].CreatedAt.UnixMicro())
	}

	list := make([]*pb.InteractionItem, 0, len(items))

	for _, item := range items {
		list = append(list, &pb.InteractionItem{
			ContentId: item.ContentId,
			CreatedAt: item.CreatedAt.UnixMicro(),
		})
	}

	return &pb.GetInteractionListResp{
		Items:      list,
		NextCursor: nextCursor,
		HasMore:    hasMore,
	}, nil
}
