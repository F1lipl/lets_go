package logic

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"time"

	"interestserver/rpc/internal/model"
	"interestserver/rpc/internal/retry"
	"interestserver/rpc/internal/svc"
	"interestserver/rpc/pb"

	"github.com/google/uuid"
	"github.com/zeromicro/go-zero/core/logx"
	"github.com/zeromicro/go-zero/core/stores/redis"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

const (
	interactionTimeout  = 500 * time.Millisecond
	interactionCacheTTL = 3 * time.Minute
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
	if err := l.ctx.Err(); err != nil {
		return nil, status.FromContextError(err).Err()
	}
	userID, err := uuid.Parse(in.GetUserId())
	if err != nil || userID == uuid.Nil {
		return nil, status.Error(codes.InvalidArgument, "invalid user_id")
	}
	contentID, err := uuid.Parse(in.GetContentId())
	if err != nil || contentID == uuid.Nil {
		return nil, status.Error(codes.InvalidArgument, "invalid content_id")
	}

	key := fmt.Sprintf("interest:{%s}:status", userID.String())
	field := contentID.String()
	if hit := l.cachedStatus(l.ctx, key, field); hit != nil {
		return hit, nil
	}
	if err := l.ctx.Err(); err != nil {
		return nil, status.FromContextError(err).Err()
	}

	// Only requests for the same user AND content can share the result.
	resp, _, err := l.svcCtx.SingleFlight.DoEx(key+":"+field, func() (any, error) {
		ctx, cancel := context.WithTimeout(context.WithoutCancel(l.ctx), interactionTimeout)
		defer cancel()
		if hit := l.cachedStatus(ctx, key, field); hit != nil {
			return hit, nil
		}

		row, dbErr := retry.Do(ctx, retry.MySQLReadPolicy(), func() (*model.UserContentInteraction, error) {
			// goctl represents BINARY(16) with a string containing raw bytes.
			return l.svcCtx.InteractionModel.FindOneByUserIdContentId(ctx, string(userID[:]), string(contentID[:]))
		})
		var flag uint8
		switch {
		case errors.Is(dbErr, model.ErrNotFound):
			// Cache 0 for a missing relationship.
		case dbErr != nil:
			return nil, dbErr
		default:
			flag = uint8(row.IsLiked | row.IsFavorited<<1)
		}

		_, cacheErr := l.svcCtx.Redis.EvalCtx(ctx, cacheInteraction, []string{key},
			field, strconv.Itoa(int(flag)), int(interactionCacheTTL/time.Second))
		if cacheErr != nil {
			l.Errorf("cache interaction status: %v", cacheErr)
		}
		return interactionStatus(flag), nil
	})
	if ctxErr := l.ctx.Err(); ctxErr != nil {
		return nil, status.FromContextError(ctxErr).Err()
	}
	if err != nil {
		if errors.Is(err, context.DeadlineExceeded) || errors.Is(err, context.Canceled) {
			return nil, status.FromContextError(err).Err()
		}
		l.Errorf("query interaction status: %v", err)
		return nil, status.Error(codes.Internal, "failed to query interaction status")
	}
	return resp.(*pb.InteractionStatus), nil
}

func (l *GetInteractionStatusLogic) cachedStatus(ctx context.Context, key, field string) *pb.InteractionStatus {
	value, err := l.svcCtx.Redis.HgetCtx(ctx, key, field)
	if err != nil {
		if !errors.Is(err, redis.Nil) {
			l.Errorf("read interaction cache: %v", err)
		}
		return nil
	}

	resp, err := parseInteractionStatus(value)
	if err != nil {
		l.Errorf("parse interaction cache: %v", err)
		return nil
	}
	return resp
}

// Repair invalid fields without overwriting a valid concurrent fill.
// Expire the whole hash without extending its lifetime on every fill.
const cacheInteraction = `
local current = redis.call('HGET', KEYS[1], ARGV[1])
if not current or not string.match(current, '^[0-3]$') then
    redis.call('HSET', KEYS[1], ARGV[1], ARGV[2])
end
local ttl = redis.call('TTL', KEYS[1])
if ttl < 0 or ttl > tonumber(ARGV[3]) then
    redis.call('EXPIRE', KEYS[1], ARGV[3])
end
return 1
`

func parseInteractionStatus(value string) (*pb.InteractionStatus, error) {
	if len(value) != 1 || value[0] < '0' || value[0] > '3' {
		return nil, errors.New("invalid interaction status")
	}
	return interactionStatus(value[0] - '0'), nil
}

func interactionStatus(flag uint8) *pb.InteractionStatus {
	return &pb.InteractionStatus{
		IsLiked:     flag&1 != 0,
		IsFavorited: flag&2 != 0,
	}
}
