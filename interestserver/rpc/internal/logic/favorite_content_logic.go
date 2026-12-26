package logic

import (
	"context"
	"errors"
	"time"

	"interestserver/rpc/internal/svc"
	"interestserver/rpc/pb"

	"github.com/google/uuid"
	"github.com/zeromicro/go-zero/core/logx"
	"github.com/zeromicro/go-zero/core/stores/redis"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

type FavoriteContentLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

func NewFavoriteContentLogic(ctx context.Context, svcCtx *svc.ServiceContext) *FavoriteContentLogic {
	return &FavoriteContentLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// 收藏
func (l *FavoriteContentLogic) FavoriteContent(in *pb.InteractionReq) (*pb.InteractionResp, error) {
	userID, err := uuid.Parse(in.GetUserId())
	if err != nil || userID == uuid.Nil {
		return nil, status.Error(codes.InvalidArgument, "invalid user_id")
	}
	contentID, err := uuid.Parse(in.GetContentId())
	if err != nil || contentID == uuid.Nil {
		return nil, status.Error(codes.InvalidArgument, "invalid content_id")
	}

	ctx, cancel := context.WithTimeout(l.ctx, interactionTimeout)
	defer cancel()
	changed, err := l.svcCtx.InteractionModel.Favorite(ctx, userID.String(), contentID.String())
	if err != nil {
		if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
			return nil, status.FromContextError(err).Err()
		}
		l.Errorf("favorite content: %v", err)
		return nil, status.Error(codes.Internal, "failed to favorite content")
	}
	if changed {
		invalidateInteractionStatus(l.svcCtx.Redis, userID.String(), contentID.String())
	}
	return &pb.InteractionResp{Success: true, Changed: changed}, nil
}

func invalidateInteractionStatus(cache *redis.Redis, userID, contentID string) {
	key := "interest:{" + userID + "}:status"
	remove := func() {
		ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
		defer cancel()
		if _, err := cache.HdelCtx(ctx, key, contentID); err != nil {
			logx.Errorf("delete interaction cache: %v", err)
		}
	}
	remove()
	// 清理并发查询在首次删除后回填的旧状态。
	time.AfterFunc(time.Second, remove)
}
