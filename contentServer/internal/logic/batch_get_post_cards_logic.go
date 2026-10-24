// Code scaffolded by goctl. Safe to edit.
// goctl 1.10.2

package logic

import (
	"context"
	"strings"

	"contentserver/internal/domain"
	"contentserver/internal/ecode"
	"contentserver/internal/respository"
	"contentserver/internal/svc"
	"contentserver/internal/types"

	"github.com/zeromicro/go-zero/core/logx"
)

type BatchGetPostCardsLogic struct {
	logx.Logger
	ctx    context.Context
	svcCtx *svc.ServiceContext
}

func NewBatchGetPostCardsLogic(ctx context.Context, svcCtx *svc.ServiceContext) *BatchGetPostCardsLogic {
	return &BatchGetPostCardsLogic{
		Logger: logx.WithContext(ctx),
		ctx:    ctx,
		svcCtx: svcCtx,
	}
}

func (l *BatchGetPostCardsLogic) BatchGetPostCards(req *types.BatchGetPostCardsRequest) (*types.BatchGetPostCardsData, error) {
	if req == nil {
		return nil, ecode.New(ecode.InvalidRequest)
	}
	if err := req.Validate(); err != nil {
		return nil, ecode.Wrap(ecode.InvalidBatchPostIDs, err)
	}
	ids, seen := make([]string, 0, len(req.PostIds)), make(map[string]bool, len(req.PostIds))
	for _, raw := range req.PostIds {
		id, err := domain.ParsePostID(strings.TrimSpace(raw))
		if err != nil {
			return nil, ecode.Wrap(ecode.InvalidBatchPostIDs, err)
		}
		if seen[id.String()] {
			return nil, ecode.New(ecode.InvalidBatchPostIDs)
		}
		seen[id.String()] = true
		ids = append(ids, id.String())
	}
	repo := respository.NewPostRepository()
	cards, err := repo.FindPublicCardsByIDs(l.ctx, l.svcCtx.DB, ids, false)
	if err != nil {
		return nil, err
	}
	byID := make(map[string]domain.PostCard, len(cards))
	for _, card := range cards {
		byID[card.PostID.String()] = card
	}
	ordered := make([]domain.PostCard, 0, len(cards))
	for _, id := range ids {
		if card, ok := byID[id]; ok {
			ordered = append(ordered, card)
		}
	}
	items, err := publishedCardViews(l.ctx, repo, l.svcCtx.DB, ordered, supplementLookupTimeout(l.svcCtx.Config.PostSupplementLookupTimeoutMs))
	if err != nil {
		return nil, err
	}
	return &types.BatchGetPostCardsData{Items: items}, nil
}
