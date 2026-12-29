// Code scaffolded by goctl. Safe to edit.
// goctl 1.10.2

package logic

import (
	"context"
	"time"

	"contentserver/internal/documentstore"
	"contentserver/internal/domain"
	"contentserver/internal/ecode"
	"contentserver/internal/identity"
	"contentserver/internal/respository"
	"contentserver/internal/svc"
	"contentserver/internal/types"

	"github.com/zeromicro/go-zero/core/logx"
	"github.com/zeromicro/go-zero/core/stores/sqlx"
)

type GetPostDraftLogic struct {
	logx.Logger
	ctx    context.Context
	svcCtx *svc.ServiceContext
}

func NewGetPostDraftLogic(ctx context.Context, svcCtx *svc.ServiceContext) *GetPostDraftLogic {
	return &GetPostDraftLogic{
		Logger: logx.WithContext(ctx),
		ctx:    ctx,
		svcCtx: svcCtx,
	}
}

func (l *GetPostDraftLogic) GetPostDraft(req *types.GetPostDraftRequest) (*types.GetPostDraftData, error) {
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
	return readPostDraft(l.ctx, respository.NewDraftRepository(), respository.NewPostRepository(), l.svcCtx.DB, id, actorID, l.svcCtx.Documents)
}

type draftReader interface {
	FindDraft(context.Context, sqlx.SqlConn, domain.DraftID) (*domain.PostDraft, error)
}
type draftPostReader interface {
	FindPost(context.Context, sqlx.SqlConn, domain.PostID) (*domain.Post, error)
}

func readPostDraft(ctx context.Context, drafts draftReader, posts draftPostReader, conn sqlx.SqlConn, id domain.DraftID, actorID domain.UserID, store documentstore.Store) (*types.GetPostDraftData, error) {
	draft, err := drafts.FindDraft(ctx, conn, id)
	if err != nil {
		return nil, err
	}
	if draft == nil || draft.DraftID != id {
		return nil, domain.ErrDraftPostMismatch
	}
	if draft.AuthorID != actorID {
		return nil, domain.ErrPostOperationNotAllowed
	}
	visibility := draft.Visibility
	var postVersion uint64
	var postID, base string
	if !draft.PostID.IsZero() {
		post, err := posts.FindPost(ctx, conn, draft.PostID)
		if err != nil {
			return nil, err
		}
		if err = post.CanManage(actorID); err != nil {
			return nil, err
		}
		if post.PostID != draft.PostID {
			return nil, domain.ErrDraftPostMismatch
		}
		postID, base = draft.PostID.String(), draft.BaseRevisionID.String()
		postVersion, visibility = post.Version, post.Visibility
	}
	value, err := visibilityValue(visibility)
	if err != nil {
		return nil, err
	}
	document, err := loadPostDocument(ctx, store, draft.DocumentID)
	if err != nil {
		return nil, err
	}
	return &types.GetPostDraftData{
		DraftId: id.String(), PostId: postID, BaseRevisionId: base, Status: "draft", Visibility: value,
		Title: draft.Title, Summary: draft.Summary, HasCover: draft.Cover != nil, Cover: coverView(draft.Cover),
		Document:    document,
		TagNames:    append(make([]string, 0, len(draft.TagNames)), draft.TagNames...),
		PostVersion: postVersion, DraftVersion: draft.Version,
		UpdatedAt: draft.UpdatedAt.Format(time.RFC3339Nano),
	}, nil
}
