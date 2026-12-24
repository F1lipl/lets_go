package logic

import (
	"context"

	"interestserver/rpc/internal/svc"
	"interestserver/rpc/pb"

	"github.com/zeromicro/go-zero/core/logx"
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
	// todo: add your logic here and delete this line

	return &pb.InteractionResp{}, nil
}
