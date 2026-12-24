package logic

import (
	"context"

	"interestserver/rpc/internal/svc"
	"interestserver/rpc/pb"

	"github.com/zeromicro/go-zero/core/logx"
)

type UnfavoriteContentLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

func NewUnfavoriteContentLogic(ctx context.Context, svcCtx *svc.ServiceContext) *UnfavoriteContentLogic {
	return &UnfavoriteContentLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// 取消收藏
func (l *UnfavoriteContentLogic) UnfavoriteContent(in *pb.InteractionReq) (*pb.InteractionResp, error) {
	// todo: add your logic here and delete this line

	return &pb.InteractionResp{}, nil
}
