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

// GetFavoriteContentList 按收藏时间倒序查询，直接读取 MySQL。
func (l *GetFavoriteContentListLogic) GetFavoriteContentList(in *pb.GetInteractionListReq) (*pb.GetInteractionListResp, error) {
	return interactionListPage(l.ctx, in, "favorite", l.svcCtx.InteractionModel.FindFavoriteListByUserID)
}
