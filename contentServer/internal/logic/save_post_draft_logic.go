// Code scaffolded by goctl. Safe to edit.
// goctl 1.10.2

package logic

import (
	"context"
	"time"

	"contentserver/internal/domain"
	"contentserver/internal/ecode"
	"contentserver/internal/identity"
	"contentserver/internal/respository"
	"contentserver/internal/svc"
	"contentserver/internal/types"

	"github.com/zeromicro/go-zero/core/logx"
)

type SavePostDraftLogic struct {
	logx.Logger
	ctx    context.Context
	svcCtx *svc.ServiceContext
}

func NewSavePostDraftLogic(ctx context.Context, svcCtx *svc.ServiceContext) *SavePostDraftLogic {
	return &SavePostDraftLogic{
		Logger: logx.WithContext(ctx),
		ctx:    ctx,
		svcCtx: svcCtx,
	}
}

func (l *SavePostDraftLogic) SavePostDraft(req *types.SavePostDraftRequest) (*types.SavePostDraftData, error) {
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
	content, err := draftContentFromRequest(req.Title, req.Summary, req.Cover, req.Document, req.TagNames)
	if err != nil {
		return nil, err
	}
	repo := respository.NewDraftRepository()
	current, err := repo.FindDraft(l.ctx, l.svcCtx.DB, id)
	if err != nil {
		return nil, err
	}
	draft, err := current.Replace(actorID, req.ExpectedDraftVersion, content, time.Now())
	if err != nil {
		return nil, err
	}
	if req.Visibility != "" {
		if !draft.PostID.IsZero() {
			return nil, domain.ErrInvalidVisibility
		}
		draft.Visibility, err = domain.ParseVisibility(req.Visibility)
		if err != nil {
			return nil, err
		}
	}
	if err := storeDraftDocument(l.ctx, l.svcCtx.Documents, content); err != nil {
		return nil, err
	}
	if err := repo.SavePostDraft(l.ctx, l.svcCtx.DB, draft); err != nil {
		return nil, err
	}
	return &types.SavePostDraftData{DraftId: id.String(), DraftVersion: draft.Version, UpdatedAt: draft.UpdatedAt.Format(time.RFC3339Nano)}, nil
}
