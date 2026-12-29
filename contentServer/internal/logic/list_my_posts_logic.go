// Code scaffolded by goctl. Safe to edit.
// goctl 1.10.2

package logic

import (
	"context"
	"time"

	"contentserver/internal/domain"
	"contentserver/internal/ecode"
	"contentserver/internal/identity"
	"contentserver/internal/model"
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
	list := model.ListPublishedByAuthor
	status := "published"
	switch req.Status {
	case "", "published":
	case "draft":
		status = "draft"
		list = model.ListDraftsByAuthor
	default:
		return nil, domain.ErrInvalidLifecycleStatus
	}
	filter := authorID.String() + ":" + req.Status
	after, err := decodePostCursor(req.Cursor, "mine-v2", filter)
	if err != nil {
		return nil, err
	}
	rows, err := list(l.ctx, l.svcCtx.DB, authorID.String(), after.At, after.ID, limit+1)
	if err != nil {
		return nil, err
	}
	data := &types.ListMyPostsData{Items: []types.CreatorPostCard{}, HasMore: len(rows) > limit}
	if data.HasMore {
		rows = rows[:limit]
	}
	for _, row := range rows {
		visibility, err := visibilityValue(domain.Visibility(row.Visibility))
		if err != nil {
			return nil, err
		}
		item := types.CreatorPostCard{PostId: row.PostID.String, DraftId: row.DraftID.String, Title: row.Title, Summary: row.Summary,
			HasCover: row.CoverAssetID.Valid, Status: status, Visibility: visibility, PostVersion: row.PostVersion,
			DraftVersion: row.DraftVersion, HasUnpublishedChanges: row.DraftID.Valid, PublishedRevisionId: row.RevisionID.String,
			UpdatedAt: row.UpdatedAt.Format(time.RFC3339Nano)}
		if row.CoverAssetID.Valid {
			item.Cover = types.CoverView{AssetId: row.CoverAssetID.String, FocusX: row.CoverFocusX.Float64, FocusY: row.CoverFocusY.Float64, CropStyle: row.CoverCropStyle}
		}
		if row.PublishedAt.Valid {
			item.PublishedAt = row.PublishedAt.Time.Format(time.RFC3339Nano)
		}
		data.Items = append(data.Items, item)
	}
	if data.HasMore {
		last := rows[len(rows)-1]
		id := last.PostID.String
		if status == "draft" {
			id = last.DraftID.String
		}
		data.NextCursor = encodePostCursor("mine-v2", filter, domain.PostListPosition{At: last.CursorAt, ID: id})
	}
	return data, nil
}
