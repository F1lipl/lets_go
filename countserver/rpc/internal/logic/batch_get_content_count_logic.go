package logic

import (
	"context"

	"countserver/rpc/internal/svc"
	"countserver/rpc/pb"

	"github.com/zeromicro/go-zero/core/logx"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

type BatchGetContentCountLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

func NewBatchGetContentCountLogic(ctx context.Context, svcCtx *svc.ServiceContext) *BatchGetContentCountLogic {
	return &BatchGetContentCountLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

func (l *BatchGetContentCountLogic) BatchGetContentCount(in *pb.BatchGetContentCountReq) (*pb.BatchGetContentCountResp, error) {
	return nil, status.Error(codes.Unimplemented, "批量查询尚未实现")
}
