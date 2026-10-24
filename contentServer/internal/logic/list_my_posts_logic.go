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

type ListMyPostsLogic struct {
	logx.Logger
	ctx    context.Context
	svcCtx *svc.ServiceContext
}

func NewListMyPostsLogic(ctx context.Context, svcCtx *svc.ServiceContext) *ListMyPostsLogic {
	return &ListMyPostsLogic{
		Logger: logx.WithContext(ctx),
		ctx:    ctx,
		svcCtx: svcCtx,
	}
}

func (l *ListMyPostsLogic) ListMyPosts(req *types.ListMyPostsRequest) (*types.ListMyPostsData, error) {
	if req == nil {
		return nil, ecode.New(ecode.InvalidRequest)
	}
	user, err := identity.FromContext(l.ctx)
	if err != nil {
		return nil, ecode.Wrap(ecode.RequestIdentityInvalid, err)
	}
	authorID, err := domain.ParseUserID(user.UserID)
	if err != nil {
		return nil, err
	}
	limit, err := pageLimit(req.Limit, 30)
	if err != nil {
		return nil, err
	}
	var status domain.LifecycleStatus
	switch req.Status {
	case "":
	case "draft":
		status = domain.LifecycleDraft
	case "published":
		status = domain.LifecyclePublished
	default:
		return nil, domain.ErrInvalidLifecycleStatus
	}
	filter := authorID.String() + ":" + req.Status
	after, err := decodePostCursor(req.Cursor, "mine", filter)
	if err != nil {
		return nil, err
	}
	rows, err := respository.NewPostRepository().ListAuthorPosts(l.ctx, l.svcCtx.DB, authorID, status, after, limit+1)
	if err != nil {
		return nil, err
	}
	data := &types.ListMyPostsData{Items: []types.CreatorPostCard{}, HasMore: len(rows) > limit}
	if data.HasMore {
		rows = rows[:limit]
	}
	for _, row := range rows {
		visibility, err := visibilityValue(row.Post.Visibility)
		if err != nil {
			return nil, err
		}
		status := "draft"
		if row.Post.LifecycleStatus == domain.LifecyclePublished {
			status = "published"
		}
		item := types.CreatorPostCard{PostId: row.Post.PostID.String(), Title: row.Title, Summary: row.Summary,
			HasCover: row.Cover != nil, Cover: coverView(row.Cover), Status: status, Visibility: visibility,
			PostVersion: row.Post.Version, DraftVersion: row.DraftVersion, HasUnpublishedChanges: row.HasUnpublishedChanges(), UpdatedAt: row.LastUpdatedAt().Format(time.RFC3339Nano)}
		if row.Post.PublishedRevisionID != nil {
			item.PublishedRevisionId = row.Post.PublishedRevisionID.String()
		}
		if row.Post.LastPublishedAt != nil {
			item.PublishedAt = row.Post.LastPublishedAt.Format(time.RFC3339Nano)
		}
		data.Items = append(data.Items, item)
	}
	if data.HasMore {
		last := rows[len(rows)-1].Post
		data.NextCursor = encodePostCursor("mine", filter, domain.PostListPosition{At: last.CreatedAt, ID: last.PostID.String()})
	}
	return data, nil
}
