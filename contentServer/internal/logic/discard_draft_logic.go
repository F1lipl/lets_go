// Code scaffolded by goctl. Safe to edit.
// goctl 1.10.2

package logic

import (
	"context"

	"contentserver/internal/domain"
	"contentserver/internal/ecode"
	"contentserver/internal/identity"
	"contentserver/internal/respository"
	"contentserver/internal/svc"
	"contentserver/internal/types"

	"github.com/zeromicro/go-zero/core/logx"
)

type DiscardDraftLogic struct {
	logx.Logger
	ctx    context.Context
	svcCtx *svc.ServiceContext
}

func NewDiscardDraftLogic(ctx context.Context, svcCtx *svc.ServiceContext) *DiscardDraftLogic {
	return &DiscardDraftLogic{
		Logger: logx.WithContext(ctx),
		ctx:    ctx,
		svcCtx: svcCtx,
	}
}

func (l *DiscardDraftLogic) DiscardDraft(req *types.DiscardDraftRequest) (*types.DiscardDraftData, error) {
	if req == nil {
		return nil, ecode.New(ecode.InvalidRequest)
	}
	currentUser, err := identity.FromContext(l.ctx)
	if err != nil {
		return nil, ecode.Wrap(ecode.RequestIdentityInvalid, err)
	}
	actorID, err := domain.ParseUserID(currentUser.UserID)
	if err != nil {
		return nil, err
	}
	id, err := domain.ParseDraftID(req.DraftId)
	if err != nil {
		return nil, err
	}
	if req.ExpectedDraftVersion == 0 {
		return nil, domain.ErrInvalidVersion
	}
	if err = respository.NewDraftRepository().DiscardDraft(l.ctx, l.svcCtx.DB, id, actorID, req.ExpectedDraftVersion); err != nil {
		return nil, err
	}
	return &types.DiscardDraftData{DraftId: id.String()}, nil
}
