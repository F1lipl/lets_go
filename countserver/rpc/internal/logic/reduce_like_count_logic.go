package logic

import (
	"context"

	"countserver/rpc/internal/svc"
	"countserver/rpc/pb"

	"github.com/zeromicro/go-zero/core/logx"
)

type ReduceLikeCountLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

func NewReduceLikeCountLogic(ctx context.Context, svcCtx *svc.ServiceContext) *ReduceLikeCountLogic {
	return &ReduceLikeCountLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

func (l *ReduceLikeCountLogic) ReduceLikeCount(in *pb.ReduceLikeCountReq) (*pb.ReduceLikeCountResp, error) {
	if err := setContentLike(l.ctx, l.svcCtx, in.GetContentId(), in.GetUserId(), false); err != nil {
		return nil, err
	}
	return &pb.ReduceLikeCountResp{Success: true}, nil
}
