// Code scaffolded by goctl. Safe to edit.
// goctl 1.10.2

package logic

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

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
	postID, err := domain.ParsePostID(req.PostId)
	if err != nil {
		return nil, err
	}
	return readPostDraft(l.ctx, respository.NewPostRepository(), l.svcCtx.DB, postID, actorID)
}

func readPostDraft(ctx context.Context, queries respository.PostReadQueries, conn sqlx.SqlConn, postID domain.PostID, actorID domain.UserID) (*types.GetPostDraftData, error) {
	post, err := queries.FindPost(ctx, conn, postID)
	if err != nil {
		return nil, err
	}
	if err := post.CanReadDraft(actorID); err != nil {
		return nil, err
	}
	draft, err := queries.FindDraft(ctx, conn, postID)
	if err != nil {
		return nil, err
	}
	if draft == nil || post.PostID != postID || draft.PostID != postID {
		return nil, fmt.Errorf("draft does not belong to post %s", postID)
	}
	return postDraftData(post, draft)
}

// The logic layer owns the external representation. Stored document JSON is
// already validated on writes and can be embedded without decoding its blocks.
func postDraftData(post *domain.Post, draft *domain.PostDraft) (*types.GetPostDraftData, error) {
	status := "draft"
	if post.LifecycleStatus == domain.LifecyclePublished {
		status = "published"
	}
	var visibility string
	switch post.Visibility {
	case domain.VisibilityPublic:
		visibility = "public"
	case domain.VisibilityFollowers:
		visibility = "followers"
	case domain.VisibilityPrivate:
		visibility = "private"
	default:
		return nil, fmt.Errorf("post %s has invalid stored visibility", post.PostID)
	}
	cover := types.CoverView{}
	if draft.Cover != nil {
		cover.AssetId = draft.Cover.AssetID.String()
		cover.FocusX, cover.FocusY = draft.Cover.FocusX, draft.Cover.FocusY
		cover.CropStyle = draft.Cover.CropStyle
	}
	return &types.GetPostDraftData{
		PostId: post.PostID.String(), Status: status, Visibility: visibility,
		Title: draft.Title, Summary: draft.Summary, HasCover: draft.Cover != nil, Cover: cover,
		Document:    json.RawMessage(draft.Document),
		TagNames:    append(make([]string, 0, len(draft.TagNames)), draft.TagNames...),
		PostVersion: post.Version, DraftVersion: draft.Version,
		UpdatedAt: draft.UpdatedAt.Format(time.RFC3339Nano),
	}, nil
}
