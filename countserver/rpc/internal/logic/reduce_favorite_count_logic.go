package logic

import (
	"context"

	"countserver/rpc/internal/svc"
	"countserver/rpc/pb"

	"github.com/zeromicro/go-zero/core/logx"
)

type ReduceFavoriteCountLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

func NewReduceFavoriteCountLogic(ctx context.Context, svcCtx *svc.ServiceContext) *ReduceFavoriteCountLogic {
	return &ReduceFavoriteCountLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

func (l *ReduceFavoriteCountLogic) ReduceFavoriteCount(in *pb.ReduceFavoriteCountReq) (*pb.ReduceFavoriteCountResp, error) {
	// todo: add your logic here and delete this line

	return &pb.ReduceFavoriteCountResp{}, nil
}
