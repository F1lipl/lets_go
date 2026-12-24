package logic

import (
	"context"

	"interestserver/rpc/internal/svc"
	"interestserver/rpc/pb"

	"github.com/zeromicro/go-zero/core/logx"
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
	// todo: add your logic here and delete this line
	
	return &pb.InteractionResp{}, nil
}
