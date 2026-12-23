package logic

import (
	"context"
	"countserver/rpc/internal/retry"
	"strings"
	"time"

	"countserver/rpc/internal/svc"
	"countserver/rpc/pb"

	goredis "github.com/redis/go-redis/v9"
	"github.com/zeromicro/go-zero/core/logx"
	"github.com/zeromicro/go-zero/core/stores/redis"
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
	contentIds := in.ContentIds
	contentIDs := in.GetContentIds()

	if len(contentIDs) == 0 || len(contentIDs) > 100 {
		return nil, status.Error(
			codes.InvalidArgument,
			"查询数量必须在1到100之间",
		)
	}

	for _, id := range contentIDs {
		if strings.TrimSpace(id) == "" {
			return nil, status.Error(
				codes.InvalidArgument,
				"content_id 不能为空",
			)
		}
	}
	cmds, err := retry.Do(l.ctx, retry.Policy{
		Retryable:       retry.IsTransientRedis,
		MaxAttempts:     3,
		InitialInterval: 50 * time.Millisecond,
	}, func() (map[string]*goredis.MapStringStringCmd, error) {

		cmds := make(map[string]*goredis.MapStringStringCmd, len(contentIds))

		err := l.svcCtx.Redis.PipelinedCtx(
			l.ctx,
			func(pipe redis.Pipeliner) error {
				for _, id := range contentIds {
					if _, exists := cmds[id]; exists {
						continue
					}

					cmds[id] = pipe.HGetAll(l.ctx, id)
				}

				return nil
			},
		)
		return cmds, err
	})
	if err != nil {
		if l.ctx.Err() != nil {
			return nil, status.FromContextError(l.ctx.Err()).Err()
		}

		l.Errorf("批量查询计数失败: %v", err)

		if retry.IsTransientRedis(err) {
			return nil, status.Error(codes.Unavailable, "计数服务暂时不可用")
		}

		return nil, status.Error(codes.Internal, "批量查询失败")
	}

	resp := &pb.BatchGetContentCountResp{
		Counts: make(map[string]*pb.GetContentCountResp, len(cmds)),
	}

	for id, cmd := range cmds {
		fields, err := cmd.Result()
		if err != nil {
			return nil, status.Error(codes.Internal, "读取计数失败")
		}

		count, err := parseContentCount(fields)
		if err != nil {
			return nil, status.Error(codes.Internal, "计数格式错误")
		}

		resp.Counts[id] = count
	}

	return resp, nil
}
