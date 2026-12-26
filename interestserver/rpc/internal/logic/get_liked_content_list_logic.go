package logic

import (
	"context"

	"interestserver/rpc/internal/svc"
	"interestserver/rpc/pb"

	"github.com/zeromicro/go-zero/core/logx"
)

type GetLikedContentListLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

func NewGetLikedContentListLogic(ctx context.Context, svcCtx *svc.ServiceContext) *GetLikedContentListLogic {
	return &GetLikedContentListLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// 查询点赞列表
func (l *GetLikedContentListLogic) GetLikedContentList(in *pb.GetInteractionListReq) (*pb.GetInteractionListResp, error) {
	return interactionListPage(l.ctx, in, "liked", l.svcCtx.InteractionModel.FindLikedListByUserID)
}
