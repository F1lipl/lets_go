package logic

import (
	"context"
	"strings"

	"countserver/rpc/internal/svc"
	"countserver/rpc/pb"

	"github.com/zeromicro/go-zero/core/logx"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

const initContentCounts = `
for _, field in ipairs(ARGV) do
    redis.call("HSETNX", KEYS[1], field, 0)
end
return 1
`

type CreateContentCountLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

func NewCreateContentCountLogic(ctx context.Context, svcCtx *svc.ServiceContext) *CreateContentCountLogic {
	return &CreateContentCountLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

func (l *CreateContentCountLogic) CreateContentCount(in *pb.CreateContentCountReq) (*pb.CreateContentCountResp, error) {
	contentID := in.GetContentId()
	if strings.TrimSpace(contentID) == "" {
		return nil, status.Error(codes.InvalidArgument, "content_id 不能为空")
	}

	_, err := l.svcCtx.Redis.EvalCtx(l.ctx, initContentCounts, []string{contentID},
		"likes_count", "comment_count", "favorite_count", "share_count")
	if err != nil {
		if l.ctx.Err() != nil {
			return nil, status.FromContextError(l.ctx.Err()).Err()
		}
		l.Errorf("initialize counts for content %q: %v", contentID, err)
		return nil, status.Error(codes.Internal, "初始化内容计数失败")
	}

	return &pb.CreateContentCountResp{Success: true}, nil
}
