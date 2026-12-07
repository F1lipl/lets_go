package logic

import (
	"context"

	"countserver/rpc/internal/svc"
	"countserver/rpc/pb"

	"github.com/zeromicro/go-zero/core/logx"
)

type IncreaseFavoriteCountLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

func NewIncreaseFavoriteCountLogic(ctx context.Context, svcCtx *svc.ServiceContext) *IncreaseFavoriteCountLogic {
	return &IncreaseFavoriteCountLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

func (l *IncreaseFavoriteCountLogic) IncreaseFavoriteCount(in *pb.IncreaseFavoriteCountReq) (*pb.IncreaseFavoriteCountResp, error) {
	// todo: add your logic here and delete this line

	return &pb.IncreaseFavoriteCountResp{}, nil
}
