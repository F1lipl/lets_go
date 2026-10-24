package logic

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"time"

	"contentserver/internal/domain"
	"contentserver/internal/ecode"
	"contentserver/internal/respository"
	"contentserver/internal/types"
	"github.com/zeromicro/go-zero/core/logx"
	"github.com/zeromicro/go-zero/core/stores/sqlx"
)

type postListCursor struct {
	Version  int                     `json:"v"`
	Scope    string                  `json:"scope"`
	Filter   string                  `json:"filter"`
	Position domain.PostListPosition `json:"position"`
}

func pageLimit(value int64, max int64) (int, error) {
	if value == 0 {
		return 20, nil
	}
	if value < 1 || value > max {
		return 0, ecode.New(ecode.InvalidPageSize)
	}
	return int(value), nil
}

func decodePostCursor(raw, scope, filter string) (domain.PostListPosition, error) {
	if raw == "" {
		return domain.PostListPosition{}, nil
	}
	invalid := ecode.New(ecode.InvalidCursor)
	if len(raw) > 1024 {
		return domain.PostListPosition{}, invalid
	}
	data, err := base64.RawURLEncoding.DecodeString(raw)
	if err != nil {
		return domain.PostListPosition{}, invalid
	}
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	var cursor postListCursor
	if err := decoder.Decode(&cursor); err != nil {
		return domain.PostListPosition{}, invalid
	}
	if err := decoder.Decode(new(any)); err != io.EOF {
		return domain.PostListPosition{}, invalid
	}
	if cursor.Version != 1 || cursor.Scope != scope || cursor.Filter != filter {
		return domain.PostListPosition{}, invalid
	}
	if _, err := domain.ParsePostID(cursor.Position.ID); err != nil {
		return domain.PostListPosition{}, invalid
	}
	if cursor.Position.At.IsZero() {
		return domain.PostListPosition{}, invalid
	}
	return cursor.Position, nil
}

func encodePostCursor(scope, filter string, position domain.PostListPosition) string {
	raw, _ := json.Marshal(postListCursor{Version: 1, Scope: scope, Filter: filter, Position: position})
	return base64.RawURLEncoding.EncodeToString(raw)
}

func coverView(cover *domain.Cover) types.CoverView {
	if cover == nil {
		return types.CoverView{}
	}
	return types.CoverView{AssetId: cover.AssetID.String(), FocusX: cover.FocusX, FocusY: cover.FocusY, CropStyle: cover.CropStyle}
}

func visibilityValue(value domain.Visibility) (string, error) {
	switch value {
	case domain.VisibilityPublic:
		return "public", nil
	case domain.VisibilityFollowers:
		return "followers", nil
	case domain.VisibilityPrivate:
		return "private", nil
	default:
		return "", fmt.Errorf("invalid stored visibility %d", value)
	}
}

func publishedCardViews(ctx context.Context, repo *respository.PostRepository, conn sqlx.SqlConn, cards []domain.PostCard, timeout time.Duration) ([]types.PublishedPostCard, error) {
	items := make([]types.PublishedPostCard, 0, len(cards))
	if len(cards) == 0 {
		return items, nil
	}
	postIDs, revisionIDs := make([]string, 0, len(cards)), make([]string, 0, len(cards))
	for _, card := range cards {
		if !card.IsPublic() {
			continue
		}
		items = append(items, types.PublishedPostCard{
			PostId: card.PostID.String(), RevisionId: card.RevisionID.String(), AuthorId: card.AuthorID.String(),
			Visibility: "public", Title: card.Title, Summary: card.Summary, HasCover: card.Cover != nil,
			Cover: coverView(card.Cover), Tags: []types.PostTag{}, TagsStatus: "unavailable", StatsStatus: "unavailable",
			PostVersion: card.PostVersion, PublishedAt: card.PublishedAt.Format(time.RFC3339Nano),
		})
		postIDs = append(postIDs, card.PostID.String())
		revisionIDs = append(revisionIDs, card.RevisionID.String())
	}
	supplementCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	tags, tagErr := repo.FindCardTags(supplementCtx, conn, revisionIDs)
	if tagErr != nil {
		logx.WithContext(ctx).Errorw("post card tags unavailable", logx.Field("detail", tagErr.Error()))
	}
	var counts map[string]domain.PostCounts
	if supplementCtx.Err() == nil {
		var countErr error
		counts, countErr = repo.FindCardCounts(supplementCtx, conn, postIDs)
		if countErr != nil {
			logx.WithContext(ctx).Errorw("post card counts unavailable", logx.Field("detail", countErr.Error()))
		}
	}
	for i := range items {
		if tagErr == nil {
			items[i].TagsStatus = "ready"
			for _, tag := range tags[items[i].RevisionId] {
				items[i].Tags = append(items[i].Tags, types.PostTag{Id: tag.ID, Name: tag.Name})
			}
		}
		if count, ok := counts[items[i].PostId]; ok {
			items[i].StatsStatus = "ready"
			items[i].LikeCount, items[i].FavoriteCount, items[i].CommentCount = count.Likes, count.Favorites, count.Comments
		}
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	return items, nil
}
