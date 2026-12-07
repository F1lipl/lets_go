package logic

import (
	"context"
	"strconv"
	"strings"

	"countserver/rpc/internal/svc"
	"countserver/rpc/pb"

	"github.com/zeromicro/go-zero/core/logx"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

type GetContentCountLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

func NewGetContentCountLogic(ctx context.Context, svcCtx *svc.ServiceContext) *GetContentCountLogic {
	return &GetContentCountLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

func (l *GetContentCountLogic) GetContentCount(in *pb.GetContentCountReq) (*pb.GetContentCountResp, error) {
	contentID := in.GetContentId()
	if strings.TrimSpace(contentID) == "" {
		return nil, status.Error(codes.InvalidArgument, "content_id 不能为空")
	}
	fields := []string{"likes_count", "comment_count", "favorite_count", "share_count"}
	values, err := l.svcCtx.Redis.HmgetCtx(l.ctx, contentID, fields...)
	if err != nil {
		return nil, err
	}
	var resp pb.GetContentCountResp
	destinations := []*uint64{&resp.LikesCount, &resp.CommentCount, &resp.FavoriteCount, &resp.ShareCount}
	for i, dst := range destinations {
		if raw := values[i]; raw != "" {
			*dst, err = strconv.ParseUint(raw, 10, 64)
			if err != nil {
				l.Errorf("invalid %s for content %q: %v", fields[i], contentID, err)
				return nil, status.Error(codes.Internal, "内容计数格式错误")
			}
		}
	}
	return &resp, nil
}
