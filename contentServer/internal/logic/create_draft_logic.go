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

type CreateDraftLogic struct {
	logx.Logger
	ctx    context.Context
	svcCtx *svc.ServiceContext
}

func NewCreateDraftLogic(ctx context.Context, svcCtx *svc.ServiceContext) *CreateDraftLogic {
	return &CreateDraftLogic{
		Logger: logx.WithContext(ctx),
		ctx:    ctx,
		svcCtx: svcCtx,
	}
}

func (l *CreateDraftLogic) CreateDraft(req *types.CreateDraftRequest) (*types.CreateDraftData, error) {
	if req == nil {
		return nil, ecode.New(ecode.InvalidRequest)
	}
	currentUser, err := identity.FromContext(l.ctx)
	if err != nil {
		return nil, ecode.Wrap(ecode.RequestIdentityInvalid, err)
	}
	authorID, err := domain.ParseUserID(currentUser.UserID)
	if err != nil {
		return nil, err
	}
	visibility, err := domain.ParseVisibility(req.Visibility)
	if err != nil {
		return nil, err
	}
	content, err := draftContentFromRequest(req.Title, req.Summary, req.Cover, req.Document, req.TagNames)
	if err != nil {
		return nil, err
	}
	draft, err := domain.CreateNewPostDraft(authorID, visibility, content, time.Now())
	if err != nil {
		return nil, err
	}
	if err := storeDraftDocument(l.ctx, l.svcCtx.Documents, content); err != nil {
		return nil, err
	}
	if err := respository.NewDraftRepository().CreateDraft(l.ctx, l.svcCtx.DB, draft); err != nil {
		return nil, err
	}
	return draftCreated(draft), nil
}

func draftCreated(draft *domain.PostDraft) *types.CreateDraftData {
	return &types.CreateDraftData{DraftId: draft.DraftID.String(), Status: "draft", DraftVersion: draft.Version, CreatedAt: draft.CreatedAt.Format(time.RFC3339Nano)}
}
