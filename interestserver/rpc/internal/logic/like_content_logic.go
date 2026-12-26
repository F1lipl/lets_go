package logic

import (
	"context"
	"errors"

	"interestserver/rpc/internal/svc"
	"interestserver/rpc/pb"

	"github.com/google/uuid"
	"github.com/zeromicro/go-zero/core/logx"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

type LikeContentLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

func NewLikeContentLogic(ctx context.Context, svcCtx *svc.ServiceContext) *LikeContentLogic {
	return &LikeContentLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// 点赞
func (l *LikeContentLogic) LikeContent(in *pb.InteractionReq) (*pb.InteractionResp, error) {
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
	changed, err := l.svcCtx.InteractionModel.Like(ctx, userID.String(), contentID.String())
	if err != nil {
		if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
			return nil, status.FromContextError(err).Err()
		}
		l.Errorf("like content: %v", err)
		return nil, status.Error(codes.Internal, "failed to like content")
	}
	if changed {
		invalidateInteractionStatus(l.svcCtx.Redis, userID.String(), contentID.String())
	}
	return &pb.InteractionResp{Success: true, Changed: changed}, nil
}
