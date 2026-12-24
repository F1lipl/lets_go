package logic

import (
	"context"

	"interestserver/rpc/internal/svc"
	"interestserver/rpc/pb"

	"github.com/zeromicro/go-zero/core/logx"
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
	// todo: add your logic here and delete this line

	return &pb.InteractionResp{}, nil
}
