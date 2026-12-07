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

type IncreaseLikeCountLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

func NewIncreaseLikeCountLogic(ctx context.Context, svcCtx *svc.ServiceContext) *IncreaseLikeCountLogic {
	return &IncreaseLikeCountLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

func (l *IncreaseLikeCountLogic) IncreaseLikeCount(in *pb.IncreaseLikeCountReq) (*pb.IncreaseLikeCountResp, error) {
	if err := setContentLike(l.ctx, l.svcCtx, in.GetContentId(), in.GetUserId(), true); err != nil {
		return nil, err
	}
	return &pb.IncreaseLikeCountResp{
		Success: true,
	}, nil
}

const addLike = `
if redis.call("HSETNX", KEYS[1], ARGV[1], "1") == 0 then
    return 0
end
local result = redis.pcall("HINCRBY", KEYS[1], "likes_count", 1)
if type(result) == "table" and result.err then
    redis.call("HDEL", KEYS[1], ARGV[1])
    return result
end
return 1
`

const removeLike = `
if redis.call("HEXISTS", KEYS[1], ARGV[1]) == 0 then
    return 0
end
local count = tonumber(redis.call("HGET", KEYS[1], "likes_count"))
if not count or count < 1 then
    return redis.error_reply("invalid likes_count")
end
redis.call("HINCRBY", KEYS[1], "likes_count", -1)
redis.call("HDEL", KEYS[1], ARGV[1])
return 1
`

func setContentLike(ctx context.Context, svcCtx *svc.ServiceContext, contentID, userID string, liked bool) error {
	if strings.TrimSpace(contentID) == "" || strings.TrimSpace(userID) == "" {
		return status.Error(codes.InvalidArgument, "content_id 和 user_id 不能为空")
	}
	script := addLike
	if !liked {
		script = removeLike
	}
	_, err := svcCtx.Redis.EvalCtx(ctx, script, []string{contentID}, "like:user:"+userID)
	if err != nil {
		if ctx.Err() != nil {
			return status.FromContextError(ctx.Err()).Err()
		}
		logx.WithContext(ctx).Errorf("update like for content %q: %v", contentID, err)
		return status.Error(codes.Internal, "更新点赞失败")
	}
	return nil
}
