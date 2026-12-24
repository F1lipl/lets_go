package logic

import (
	"context"

	"interestserver/rpc/internal/svc"
	"interestserver/rpc/pb"

	"github.com/zeromicro/go-zero/core/logx"
)

type BatchGetInteractionStatusLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

func NewBatchGetInteractionStatusLogic(ctx context.Context, svcCtx *svc.ServiceContext) *BatchGetInteractionStatusLogic {
	return &BatchGetInteractionStatusLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// 批量查询交互状态
func (l *BatchGetInteractionStatusLogic) BatchGetInteractionStatus(in *pb.BatchGetInteractionStatusReq) (*pb.BatchGetInteractionStatusResp, error) {
	// todo: add your logic here and delete this line

	return &pb.BatchGetInteractionStatusResp{}, nil
}
