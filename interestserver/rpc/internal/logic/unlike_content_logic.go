package logic

import (
	"context"

	"interestserver/rpc/internal/svc"
	"interestserver/rpc/pb"

	"github.com/google/uuid"
	"github.com/zeromicro/go-zero/core/logx"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

type UnlikeContentLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

func NewUnlikeContentLogic(ctx context.Context, svcCtx *svc.ServiceContext) *UnlikeContentLogic {
	return &UnlikeContentLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// 取消点赞
func (l *UnlikeContentLogic) UnlikeContent(in *pb.InteractionReq) (*pb.InteractionResp, error) {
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
	changed, err := l.svcCtx.InteractionModel.CancelLike(ctx, userID.String(), contentID.String())
	if err != nil {
		l.Errorf("unlike content: %v", err)
		return nil, status.Error(codes.Internal, "failed to unlike content")
	}
	if changed {
		invalidateInteractionStatus(l.svcCtx.Redis, userID.String(), contentID.String())
	}
	return &pb.InteractionResp{
		Success: true,
		Changed: changed,
	}, nil
}
