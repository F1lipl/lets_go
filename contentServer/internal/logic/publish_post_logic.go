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

type PublishPostLogic struct {
	logx.Logger
	ctx    context.Context
	svcCtx *svc.ServiceContext
}

func NewPublishPostLogic(ctx context.Context, svcCtx *svc.ServiceContext) *PublishPostLogic {
	return &PublishPostLogic{
		Logger: logx.WithContext(ctx),
		ctx:    ctx,
		svcCtx: svcCtx,
	}
}

func (l *PublishPostLogic) PublishPost(req *types.PublishPostRequest) (*types.PublishPostData, error) {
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
	result, err := respository.NewPostRepository().PublishPost(l.ctx, l.svcCtx.DB, id, actorID, req.ExpectedPostVersion, req.ExpectedDraftVersion)
	if err != nil {
		return nil, err
	}
	if !result.Replayed && l.svcCtx.OutboxNotifier != nil {
		l.svcCtx.OutboxNotifier.NotifyOutboxCommitted()
	}
	logCommittedPostOperation(l.ctx, "publish_post", result.PostID.String(), actorID.String(),
		logx.Field("revisionId", result.RevisionID.String()),
		logx.Field("revisionNumber", result.RevisionNumber),
		logx.Field("postVersion", result.PostVersion))
	return &types.PublishPostData{
		PostId: result.PostID.String(), RevisionId: result.RevisionID.String(),
		RevisionNumber: result.RevisionNumber, PostVersion: result.PostVersion,
		Status: "published", PublishedAt: result.PublishedAt.UTC().Format(time.RFC3339Nano),
	}, nil
}
