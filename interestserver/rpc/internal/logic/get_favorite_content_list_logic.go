package logic

import (
	"context"

	"interestserver/rpc/internal/svc"
	"interestserver/rpc/pb"

	"github.com/zeromicro/go-zero/core/logx"
)

type GetFavoriteContentListLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

func NewGetFavoriteContentListLogic(ctx context.Context, svcCtx *svc.ServiceContext) *GetFavoriteContentListLogic {
	return &GetFavoriteContentListLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// 查询收藏列表
func (l *GetFavoriteContentListLogic) GetFavoriteContentList(in *pb.GetInteractionListReq) (*pb.GetInteractionListResp, error) {
	// todo: add your logic here and delete this line

	return &pb.GetInteractionListResp{}, nil
}
