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
		return nil, status.Error(codes.Internal, err.Error())
	}
	return &pb.InteractionResp{
		Success: true,
		Changed: changed,
	}, nil
}
