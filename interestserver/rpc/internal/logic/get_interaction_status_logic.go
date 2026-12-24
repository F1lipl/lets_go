package logic

import (
	"context"

	"interestserver/rpc/internal/svc"
	"interestserver/rpc/pb"

	"github.com/zeromicro/go-zero/core/logx"
)

type GetInteractionStatusLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

func NewGetInteractionStatusLogic(ctx context.Context, svcCtx *svc.ServiceContext) *GetInteractionStatusLogic {
	return &GetInteractionStatusLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// 查询交互状态
func (l *GetInteractionStatusLogic) GetInteractionStatus(in *pb.GetInteractionStatusReq) (*pb.InteractionStatus, error) {
	// todo: add your logic here and delete this line

	return &pb.InteractionStatus{}, nil
}
