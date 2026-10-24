package respository

import (
	"context"
	"errors"
	"fmt"

	"contentserver/internal/domain"
	"contentserver/internal/model"

	"github.com/zeromicro/go-zero/core/stores/sqlx"
)

// PostReadQueries exposes only database reads. The caller decides which
// version may be shown and assembles the response.
type PostReadQueries interface {
	FindPost(context.Context, sqlx.SqlConn, domain.PostID) (*domain.Post, error)
	FindDraft(context.Context, sqlx.SqlConn, domain.PostID) (*domain.PostDraft, error)
	FindRevision(context.Context, sqlx.SqlConn, domain.RevisionID) (*domain.PostRevision, error)
	FindTags(context.Context, sqlx.SqlConn, domain.RevisionID) ([]domain.PublishedTag, error)
	FindCounts(context.Context, sqlx.SqlConn, domain.PostID) (*domain.PostCounts, error)
}

func (r *PostRepository) ListPublicCards(ctx context.Context, conn sqlx.SqlConn, after domain.PostListPosition, limit int) ([]domain.PostCard, error) {
	rows, err := model.NewPostCardProjectionModel(conn).FindPublicPage(ctx, after.At, after.ID, limit)
	if err != nil {
		return nil, err
	}
	return restoreCards(rows)
}

func (r *PostRepository) FindPublicCardsByIDs(ctx context.Context, conn sqlx.SqlConn, ids []string, byRevision bool) ([]domain.PostCard, error) {
	rows, err := model.NewPostCardProjectionModel(conn).FindPublicByIDs(ctx, ids, byRevision)
	if err != nil {
		return nil, err
	}
	return restoreCards(rows)
}

func restoreCards(rows []model.PostCardProjection) ([]domain.PostCard, error) {
	cards := make([]domain.PostCard, 0, len(rows))
	for _, row := range rows {
		postID, err := domain.ParsePostID(row.PostId)
		if err != nil {
			return nil, err
		}
		revisionID, err := domain.ParseRevisionID(row.RevisionId)
		if err != nil {
			return nil, err
		}
		authorID, err := domain.ParseUserID(row.AuthorId)
		if err != nil {
			return nil, err
		}
		card := domain.PostCard{PostID: postID, RevisionID: revisionID, AuthorID: authorID,
			Title: row.Title, Summary: row.Summary, Visibility: domain.Visibility(row.Visibility),
			AvailabilityStatus: row.AvailabilityStatus, PostVersion: row.SourcePostVersion, PublishedAt: row.PublishedAt}
		if row.CoverAssetId.Valid {
			id, err := domain.ParseAssetID(row.CoverAssetId.String)
			if err != nil {
				return nil, err
			}
			card.Cover = &domain.Cover{AssetID: id}
		}
		cards = append(cards, card)
	}
	return cards, nil
}

func (r *PostRepository) ListTagRevisionKeys(ctx context.Context, conn sqlx.SqlConn, tagID string, after domain.PostListPosition, limit int) ([]domain.PostListPosition, error) {
	rows, err := model.NewPostRevisionTagModel(conn).FindRevisionKeysByTag(ctx, tagID, after.At, after.ID, limit)
	if err != nil {
		return nil, err
	}
	keys := make([]domain.PostListPosition, 0, len(rows))
	for _, row := range rows {
		keys = append(keys, domain.PostListPosition{At: row.CreatedAt, ID: row.ID})
	}
	return keys, nil
}

func (r *PostRepository) FindCardTags(ctx context.Context, conn sqlx.SqlConn, ids []string) (map[string][]domain.PublishedTag, error) {
	rows, err := model.NewPostRevisionTagModel(conn).FindByRevisionIDs(ctx, ids)
	if err != nil {
		return nil, err
	}
	result := make(map[string][]domain.PublishedTag, len(ids))
	for _, row := range rows {
		result[row.RevisionId] = append(result[row.RevisionId], domain.PublishedTag{ID: row.TagId, Name: row.TagNameSnapshot})
	}
	return result, nil
}

func (r *PostRepository) FindCardCounts(ctx context.Context, conn sqlx.SqlConn, ids []string) (map[string]domain.PostCounts, error) {
	rows, err := model.NewPostStatsModel(conn).FindByIDs(ctx, ids)
	if err != nil {
		return nil, err
	}
	result := make(map[string]domain.PostCounts, len(rows))
	for _, row := range rows {
		result[row.PostId] = domain.PostCounts{Likes: row.LikeCount, Favorites: row.FavoriteCount, Comments: row.CommentCount}
	}
	return result, nil
}

func (r *PostRepository) ListAuthorPosts(ctx context.Context, conn sqlx.SqlConn, authorID domain.UserID, status domain.LifecycleStatus, after domain.PostListPosition, limit int) ([]domain.CreatorPostSummary, error) {
	rows, err := model.NewPostModel(conn).FindByAuthor(ctx, authorID.String(), uint64(status), after.At, after.ID, limit)
	if err != nil {
		return nil, err
	}
	ids, revisionIDs := make([]string, 0, len(rows)), make([]string, 0, len(rows))
	for _, row := range rows {
		ids = append(ids, row.PostId)
		if row.PublishedRevisionId.Valid {
			revisionIDs = append(revisionIDs, row.PublishedRevisionId.String)
		}
	}
	drafts, err := model.NewPostDraftModel(conn).FindSummaries(ctx, ids)
	if err != nil {
		return nil, err
	}
	versions, err := model.NewPostRevisionModel(conn).FindPublicationVersions(ctx, revisionIDs)
	if err != nil {
		return nil, err
	}
	draftByID := make(map[string]model.PostDraftSummary, len(drafts))
	for _, draft := range drafts {
		draftByID[draft.PostId] = draft
	}
	versionByID := make(map[string]model.PostPublicationVersion, len(versions))
	for _, version := range versions {
		versionByID[version.RevisionId] = version
	}
	result := make([]domain.CreatorPostSummary, 0, len(rows))
	for _, row := range rows {
		post, err := restorePost(&row)
		if err != nil {
			return nil, err
		}
		draft, ok := draftByID[row.PostId]
		if !ok {
			return nil, fmt.Errorf("post %s has no stored draft", row.PostId)
		}
		item := domain.CreatorPostSummary{Post: post, Title: draft.Title, Summary: draft.Summary, DraftVersion: draft.DraftVersion, DraftUpdatedAt: draft.UpdatedAt}
		if draft.CoverAssetId.Valid {
			id, err := domain.ParseAssetID(draft.CoverAssetId.String)
			if err != nil {
				return nil, err
			}
			item.Cover = &domain.Cover{AssetID: id, FocusX: draft.CoverFocusX.Float64, FocusY: draft.CoverFocusY.Float64, CropStyle: draft.CoverCropStyle}
		}
		if post.PublishedRevisionID != nil {
			version, ok := versionByID[post.PublishedRevisionID.String()]
			if !ok || version.PostId != row.PostId {
				return nil, fmt.Errorf("post %s has no current publication metadata", row.PostId)
			}
			item.PublishedDraftVersion = version.SourceDraftVersion
		}
		result = append(result, item)
	}
	return result, nil
}

var _ PostReadQueries = (*PostRepository)(nil)

func (r *PostRepository) FindDraft(ctx context.Context, conn sqlx.SqlConn, postID domain.PostID) (*domain.PostDraft, error) {
	row, err := model.NewPostDraftModel(conn).FindOne(ctx, postID.String())
	if errors.Is(err, model.ErrNotFound) {
		return nil, domain.ErrDraftNotFound
	}
	if err != nil {
		return nil, err
	}
	return restoreDraft(row)
}

func (r *PostRepository) FindPost(ctx context.Context, conn sqlx.SqlConn, postID domain.PostID) (*domain.Post, error) {
	postRow, err := model.NewPostModel(conn).FindOne(ctx, postID.String())
	if errors.Is(err, model.ErrNotFound) {
		return nil, domain.ErrPostNotFound
	}
	if err != nil {
		return nil, err
	}
	return restorePost(postRow)
}

func (r *PostRepository) FindRevision(ctx context.Context, conn sqlx.SqlConn, revisionID domain.RevisionID) (*domain.PostRevision, error) {
	revisionRow, err := model.NewPostRevisionModel(conn).FindOne(ctx, revisionID.String())
	if errors.Is(err, model.ErrNotFound) {
		return nil, domain.ErrRevisionNotFound
	}
	if err != nil {
		return nil, err
	}
	return restoreRevision(revisionRow)
}

func restoreRevision(row *model.PostRevision) (*domain.PostRevision, error) {
	revisionID, err := domain.ParseRevisionID(row.RevisionId)
	if err != nil {
		return nil, err
	}
	postID, err := domain.ParsePostID(row.PostId)
	if err != nil {
		return nil, err
	}
	revision := &domain.PostRevision{
		RevisionId: revisionID, PostId: postID, RevisionNumber: row.RevisionNumber,
		SourceDraftVersion: row.SourceDraftVersion, DocumentSchemaVersion: row.DocumentSchemaVersion,
		PlainText: row.PlainText, BlockCount: row.BlockCount, ImageCount: row.ImageCount,
		Title: row.Title, Summary: row.Summary, Document: row.DocumentJson, PublishedAt: row.PublishedAt,
	}
	if row.CoverAssetId.Valid {
		assetID, err := domain.ParseAssetID(row.CoverAssetId.String)
		if err != nil {
			return nil, err
		}
		revision.Cover = &domain.Cover{
			AssetID: assetID, FocusX: row.CoverFocusX.Float64,
			FocusY: row.CoverFocusY.Float64, CropStyle: row.CoverCropStyle,
		}
	}
	return revision, nil
}

func (r *PostRepository) FindAssetRefs(ctx context.Context, conn sqlx.SqlConn, revisionID domain.RevisionID) ([]domain.AssetID, error) {
	rows, err := model.NewContentAssetRefModel(conn).FindByOwner(ctx, 2, revisionID.String())
	if err != nil {
		return nil, err
	}
	ids := make([]domain.AssetID, 0, len(rows))
	for _, row := range rows {
		id, err := domain.ParseAssetID(row.AssetId)
		if err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	return ids, nil
}

func (r *PostRepository) FindReadyAssets(ctx context.Context, conn sqlx.SqlConn, ids []domain.AssetID) ([]domain.PublishedAsset, error) {
	values := make([]string, len(ids))
	for i, id := range ids {
		values[i] = id.String()
	}
	rows, err := model.NewMediaAssetModel(conn).FindReadyByIDs(ctx, values)
	if err != nil {
		return nil, err
	}
	assets := make([]domain.PublishedAsset, 0, len(rows))
	for _, row := range rows {
		id, err := domain.ParseAssetID(row.AssetId)
		if err != nil {
			return nil, err
		}
		assets = append(assets, domain.PublishedAsset{
			ID: id, MimeType: row.MimeType,
			Width: row.Width.Int64, Height: row.Height.Int64,
		})
	}
	return assets, nil
}

func (r *PostRepository) FindTags(ctx context.Context, conn sqlx.SqlConn, revisionID domain.RevisionID) ([]domain.PublishedTag, error) {
	rows, err := model.NewPostRevisionTagModel(conn).FindByRevisionId(ctx, revisionID.String())
	if err != nil {
		return nil, err
	}
	tags := make([]domain.PublishedTag, 0, len(rows))
	for _, row := range rows {
		tags = append(tags, domain.PublishedTag{ID: row.TagId, Name: row.TagNameSnapshot})
	}
	return tags, nil
}

func (r *PostRepository) FindCounts(ctx context.Context, conn sqlx.SqlConn, postID domain.PostID) (*domain.PostCounts, error) {
	row, err := model.NewPostStatsModel(conn).FindOne(ctx, postID.String())
	if errors.Is(err, model.ErrNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &domain.PostCounts{
		Likes: row.LikeCount, Favorites: row.FavoriteCount, Comments: row.CommentCount,
	}, nil
}
