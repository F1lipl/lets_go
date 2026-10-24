// Code scaffolded by goctl. Safe to edit.
// goctl 1.10.2

package logic

import (
	"context"

	"contentserver/internal/domain"
	"contentserver/internal/ecode"
	"contentserver/internal/respository"
	"contentserver/internal/svc"
	"contentserver/internal/types"

	"github.com/zeromicro/go-zero/core/logx"
)

type SearchTagsLogic struct {
	logx.Logger
	ctx    context.Context
	svcCtx *svc.ServiceContext
}

func NewSearchTagsLogic(ctx context.Context, svcCtx *svc.ServiceContext) *SearchTagsLogic {
	return &SearchTagsLogic{
		Logger: logx.WithContext(ctx),
		ctx:    ctx,
		svcCtx: svcCtx,
	}
}

func (l *SearchTagsLogic) SearchTags(req *types.SearchTagsRequest) (*types.SearchTagsData, error) {
	if req == nil {
		return nil, ecode.New(ecode.InvalidRequest)
	}
	limit, err := pageLimit(req.Limit, 50)
	if err != nil {
		return nil, err
	}
	names, err := domain.PrepareTagNames([]string{req.Keyword})
	if err != nil {
		return nil, err
	}
	tags, err := respository.NewTagRepository().SearchTags(l.ctx, l.svcCtx.DB, names[0].Normalized, limit)
	if err != nil {
		return nil, err
	}
	data := &types.SearchTagsData{Items: []types.PostTag{}}
	for _, tag := range tags {
		if tag.Available() {
			data.Items = append(data.Items, types.PostTag{Id: tag.ID, Name: tag.Name})
		}
	}
	return data, nil
}
