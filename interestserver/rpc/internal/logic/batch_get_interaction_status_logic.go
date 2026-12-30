package logic

import (
	"context"
	"errors"
	"strconv"
	"time"

	"interestserver/rpc/internal/model"
	"interestserver/rpc/internal/retry"
	"interestserver/rpc/internal/svc"
	"interestserver/rpc/pb"

	"github.com/google/uuid"
	"github.com/zeromicro/go-zero/core/logx"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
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
	if err := l.ctx.Err(); err != nil {
		return nil, status.FromContextError(err).Err()
	}
	userID, err := uuid.Parse(in.GetUserId())
	if err != nil || userID == uuid.Nil {
		return nil, status.Error(codes.InvalidArgument, "invalid user_id")
	}
	ids := in.GetContentIds()
	if len(ids) == 0 || len(ids) > 100 {
		return nil, status.Error(codes.InvalidArgument, "content_ids must contain 1 to 100 items")
	}

	// 用规范 UUID 去重、查询，回包保留调用方传入的字符串作为 map 的键。
	fields := make([]string, 0, len(ids))
	canonical := make(map[string]string, len(ids))
	states := make(map[string]*pb.InteractionStatus, len(ids))
	for i, raw := range ids {
		id, err := uuid.Parse(raw)
		if err != nil || id == uuid.Nil {
			return nil, status.Errorf(codes.InvalidArgument, "invalid content_ids[%d]", i)
		}
		field := id.String()
		canonical[raw] = field
		if _, seen := states[field]; !seen {
			fields = append(fields, field)
			states[field] = nil
		}
	}

	key := "interest:{" + userID.String() + "}:status"
	cacheCtx, cancel := context.WithTimeout(l.ctx, 100*time.Millisecond)
	values, err := l.svcCtx.Redis.HmgetCtx(cacheCtx, key, fields...)
	cancel()
	if err != nil {
		l.Errorf("read batch interaction cache: %v", err)
	}
	missing := make([]string, 0, len(fields))
	for i, field := range fields {
		if err == nil && i < len(values) {
			if hit, parseErr := parseInteractionStatus(values[i]); parseErr == nil {
				states[field] = hit
				continue
			}
		}
		missing = append(missing, field)
	}
	if len(missing) > 0 {
		if err := l.loadMissing(userID.String(), key, missing, states); err != nil {
			return nil, err
		}
	}
	if err := l.ctx.Err(); err != nil {
		return nil, status.FromContextError(err).Err()
	}
	resp := &pb.BatchGetInteractionStatusResp{Statuses: make(map[string]*pb.InteractionStatus, len(canonical))}
	for raw, field := range canonical {
		resp.Statuses[raw] = states[field]
	}
	return resp, nil
}

func (l *BatchGetInteractionStatusLogic) loadMissing(userID, key string, fields []string, states map[string]*pb.InteractionStatus) error {
	ctx, cancel := context.WithTimeout(l.ctx, interactionTimeout)
	defer cancel()
	rows, err := retry.Do(ctx, retry.MySQLReadPolicy(), func() ([]model.InteractionStatusRow, error) {
		return l.svcCtx.InteractionModel.FindInteractionStatuses(ctx, userID, fields)
	})
	if err != nil {
		if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
			return status.FromContextError(err).Err()
		}
		l.Errorf("query batch interaction status: %v", err)
		return status.Error(codes.Internal, "failed to query interaction statuses")
	}
	flags := make(map[string]uint8, len(rows))
	for _, row := range rows {
		flags[row.ContentID] = uint8(row.IsLiked | row.IsFavorited<<1)
	}
	args := make([]any, 0, 2*len(fields)+1)
	for _, field := range fields {
		// 查询成功但没有关系记录时，缓存 0。
		flag := flags[field]
		states[field] = interactionStatus(flag)
		args = append(args, field, strconv.Itoa(int(flag)))
	}
	args = append(args, int(interactionCacheTTL/time.Second))
	writeCtx, stop := context.WithTimeout(ctx, 100*time.Millisecond)
	defer stop()
	if _, err := l.svcCtx.Redis.EvalCtx(writeCtx, cacheInteraction, []string{key}, args...); err != nil {
		l.Errorf("cache batch interaction status: %v", err)
	}
	return nil
}
