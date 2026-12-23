package logic

import (
	"context"
	"strconv"
	"strings"
	"time"

	"countserver/rpc/internal/retry"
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

func parseContentCount(fields map[string]string) (*pb.GetContentCountResp, error) {
	resp := &pb.GetContentCountResp{}

	for field, dst := range map[string]*uint64{
		"likes_count":    &resp.LikesCount,
		"comment_count":  &resp.CommentCount,
		"favorite_count": &resp.FavoriteCount,
		"share_count":    &resp.ShareCount,
	} {
		if raw, ok := fields[field]; ok {
			value, err := strconv.ParseUint(raw, 10, 64)
			if err != nil {
				return nil, err
			}

			*dst = value
		}
	}

	return resp, nil
}
func (l *GetContentCountLogic) GetContentCount(in *pb.GetContentCountReq) (*pb.GetContentCountResp, error) {
	contentID := in.GetContentId()
	if strings.TrimSpace(contentID) == "" {
		return nil, status.Error(codes.InvalidArgument, "content_id 不能为空")
	}
	fields, err := retry.Do(l.ctx, retry.Policy{
		Retryable:       retry.IsTransientRedis,
		MaxAttempts:     2,
		InitialInterval: 75 * time.Millisecond,
	}, func() (map[string]string, error) {
		return l.svcCtx.Redis.HgetallCtx(l.ctx, contentID)
	})
	if err != nil {
		if l.ctx.Err() != nil {
			return nil, status.FromContextError(l.ctx.Err()).Err()
		}
		l.Errorf("read counts for content %q: %v", contentID, err)
		if retry.IsTransientRedis(err) {
			return nil, status.Error(codes.Unavailable, "计数服务暂时不可用")
		}
		return nil, status.Error(codes.Internal, "读取内容计数失败")
	}

	resp, err := parseContentCount(fields)
	if err != nil {
		l.Errorf("解析计数失败: %v", err)
		return nil, status.Error(codes.Internal, "计数格式错误")
	}

	return resp, nil
}
