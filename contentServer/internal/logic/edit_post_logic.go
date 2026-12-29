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

type EditPostLogic struct {
	logx.Logger
	ctx    context.Context
	svcCtx *svc.ServiceContext
}

func NewEditPostLogic(ctx context.Context, svcCtx *svc.ServiceContext) *EditPostLogic {
	return &EditPostLogic{
		Logger: logx.WithContext(ctx),
		ctx:    ctx,
		svcCtx: svcCtx,
	}
}

func (l *EditPostLogic) EditPost(req *types.EditPostRequest) (*types.CreateDraftData, error) {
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
	id, err := domain.ParsePostID(req.PostId)
	if err != nil {
		return nil, err
	}
	if req.ExpectedPostVersion == 0 {
		return nil, domain.ErrInvalidVersion
	}
	draft, err := respository.NewPostRepository().EditPost(l.ctx, l.svcCtx.DB, id, actorID, req.ExpectedPostVersion)
	if err != nil {
		return nil, err
	}
	return draftCreated(draft), nil
}
