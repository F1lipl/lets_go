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

type ChangePostVisibilityLogic struct {
	logx.Logger
	ctx    context.Context
	svcCtx *svc.ServiceContext
}

func NewChangePostVisibilityLogic(ctx context.Context, svcCtx *svc.ServiceContext) *ChangePostVisibilityLogic {
	return &ChangePostVisibilityLogic{
		Logger: logx.WithContext(ctx),
		ctx:    ctx,
		svcCtx: svcCtx,
	}
}

func (l *ChangePostVisibilityLogic) ChangePostVisibility(req *types.ChangePostVisibilityRequest) (*types.ChangePostVisibilityData, error) {
	if req == nil {
		return nil, ecode.New(ecode.InvalidRequest)
	}
	user, err := identity.FromContext(l.ctx)
	if err != nil {
		return nil, ecode.Wrap(ecode.RequestIdentityInvalid, err)
	}
	actorID, err := domain.ParseUserID(user.UserID)
	if err != nil {
		return nil, err
	}
	postID, err := domain.ParsePostID(req.PostId)
	if err != nil {
		return nil, err
	}
	visibility, err := domain.ParseVisibility(req.Visibility)
	if err != nil {
		return nil, err
	}
	if req.ExpectedPostVersion == 0 {
		return nil, domain.ErrInvalidVersion
	}
	changed, err := respository.NewPostRepository().ChangeVisibility(l.ctx, l.svcCtx.DB, postID, func(post *domain.Post) error {
		return post.ChangeVisibility(actorID, req.ExpectedPostVersion, visibility, time.Now().UTC().Truncate(time.Millisecond))
	})
	if err != nil {
		return nil, err
	}
	logCommittedPostOperation(l.ctx, "change_post_visibility", postID.String(), actorID.String(), logx.Field("postVersion", changed.PostVersion), logx.Field("visibility", req.Visibility))
	value, err := visibilityValue(changed.Visibility)
	if err != nil {
		return nil, err
	}
	return &types.ChangePostVisibilityData{PostId: postID.String(), Visibility: value, PostVersion: changed.PostVersion, UpdatedAt: changed.UpdatedAt.UTC().Format(time.RFC3339Nano)}, nil
}
