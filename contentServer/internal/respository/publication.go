package respository

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"sort"
	"strings"
	"time"

	"contentserver/internal/domain"
	"contentserver/internal/model"

	"github.com/google/uuid"
	"github.com/zeromicro/go-zero/core/stores/sqlx"
)

var _ domain.PostRepositoryInterface = (*PostRepository)(nil)

// Find the immutable target before locking. For edits all writers needing both
// rows lock the post first, then re-check the draft under its own lock.
func (r *PostRepository) PublishPost(ctx context.Context, conn sqlx.SqlConn, id domain.DraftID, author domain.UserID, expectedPost, expectedDraft uint64) (*domain.PublicationResult, error) {
	drafts := model.NewPostDraftModel(conn)
	target, err := drafts.FindOne(ctx, id.String())
	if errors.Is(err, model.ErrNotFound) {
		return publishedResult(ctx, conn, id, author, expectedPost, expectedDraft)
	}
	if err != nil {
		return nil, err
	}
	if target.AuthorId != author.String() {
		return nil, domain.ErrPostOperationNotAllowed
	}
	eventID, err := uuid.NewV7()
	if err != nil {
		return nil, err
	}
	revisionID, err := domain.NewRevisionID()
	if err != nil {
		return nil, err
	}
	var result *domain.PublicationResult
	err = conn.TransactCtx(ctx, func(ctx context.Context, session sqlx.Session) error {
		txConn := sqlx.NewSqlConnFromSession(session)
		postModel := model.NewPostModel(txConn)
		var post *domain.Post
		var row *model.Post
		if target.PostId.Valid {
			stored, err := postModel.FindOneForUpdate(ctx, target.PostId.String)
			if errors.Is(err, model.ErrNotFound) {
				return domain.ErrPostNotFound
			}
			if err != nil {
				return err
			}
			row = stored
			post, err = restorePost(row)
			if err != nil {
				return err
			}
			if err = post.CanManage(author); err != nil {
				return err
			}
		}
		locked, err := model.NewPostDraftModel(txConn).FindOneForUpdate(ctx, id.String())
		if errors.Is(err, model.ErrNotFound) {
			return domain.ErrDraftNotFound
		}
		if err != nil {
			return err
		}
		draft, err := restoreDraft(locked)
		if err != nil {
			return err
		}
		if err = draft.CheckVersion(author, expectedDraft); err != nil {
			return err
		}
		if locked.PostId != target.PostId {
			return domain.ErrDraftPostMismatch
		}
		if post == nil {
			post, err = domain.NewPost(author, draft.Visibility)
			if err != nil {
				return err
			}
			row = &model.Post{PostId: post.PostID.String(), AuthorId: author.String(), Visibility: uint64(post.Visibility), AvailabilityStatus: post.AvailabilityStatus}
		}
		if expectedPost != post.Version {
			return domain.ErrPostVersionConflict
		}
		postID := post.PostID
		revision, err := post.Publish(author, draft, revisionID, time.Now().UTC().Truncate(time.Millisecond))
		if err != nil {
			return err
		}
		if err := checkPublicationAssets(ctx, txConn, id.String(), row.AuthorId, revision); err != nil {
			return err
		}
		row.PublishedRevisionId = sql.NullString{String: revisionID.String(), Valid: true}
		row.RevisionSequence = post.RevisionSequence
		row.PostVersion = post.Version
		row.LifecycleStatus = uint64(post.LifecycleStatus)
		row.FirstPublishedAt = sql.NullTime{Time: *post.FirstPublishedAt, Valid: true}
		row.LastPublishedAt = sql.NullTime{Time: *post.LastPublishedAt, Valid: true}
		if !target.PostId.Valid {
			if _, err := postModel.Insert(ctx, row); err != nil {
				return err
			}
		} else if err := postModel.Update(ctx, row); err != nil {
			return err
		}
		snapshot := revisionRow(revision)
		snapshot.SourceDraftId = sql.NullString{String: id.String(), Valid: true}
		snapshot.PublishedPostVersion = sql.NullInt64{Int64: int64(post.Version), Valid: true}
		if _, err := model.NewPostRevisionModel(txConn).Insert(ctx, snapshot); err != nil {
			return err
		}
		if err := publishRevisionTags(ctx, txConn, revision, row.AuthorId); err != nil {
			return err
		}
		// Retain immutable resource references; downstream projections use revision data,
		// never the mutable draft. Cover is retained even if the draft projection is empty.
		if _, err := txConn.ExecCtx(ctx,
			"INSERT INTO content_asset_ref (owner_type,owner_id,usage_type,block_id,asset_id,sort_order,source_version) SELECT 2,?,usage_type,block_id,asset_id,sort_order,? FROM content_asset_ref WHERE owner_type=1 AND owner_id=? AND usage_type=2",
			revision.RevisionId.String(), post.Version, id.String()); err != nil {
			return err
		}
		if revision.Cover != nil {
			if _, err := txConn.ExecCtx(ctx,
				"INSERT INTO content_asset_ref (owner_type,owner_id,usage_type,block_id,asset_id,sort_order,source_version) VALUES (2,?,1,'',?,0,?)",
				revision.RevisionId.String(), revision.Cover.AssetID.String(), post.Version); err != nil {
				return err
			}
		}
		payload, err := json.Marshal(struct {
			SchemaVersion      int      `json:"schemaVersion"`
			PostID             string   `json:"postId"`
			AuthorID           string   `json:"authorId"`
			RevisionID         string   `json:"revisionId"`
			RevisionNumber     uint64   `json:"revisionNumber"`
			SourceDraftVersion uint64   `json:"sourceDraftVersion"`
			PostVersion        uint64   `json:"postVersion"`
			TagNames           []string `json:"tagNames"`
		}{1, postID.String(), post.AuthorID.String(), revision.RevisionId.String(), revision.RevisionNumber, revision.SourceDraftVersion, post.Version, revision.TagNames})
		if err != nil {
			return err
		}
		if _, err := txConn.ExecCtx(ctx,
			"INSERT INTO outbox_event (event_id,aggregate_type,aggregate_id,event_type,payload_json,occurred_at) VALUES (?,'Post',?,'PostPublished',?,?)",
			eventID.String(), postID.String(), string(payload), revision.PublishedAt); err != nil {
			return err
		}
		if err := removeDraft(ctx, txConn, id.String()); err != nil {
			return err
		}
		result = &domain.PublicationResult{PostID: postID, RevisionID: revision.RevisionId, RevisionNumber: revision.RevisionNumber, PostVersion: post.Version, PublishedAt: revision.PublishedAt}
		return nil
	})
	if errors.Is(err, domain.ErrDraftNotFound) {
		return publishedResult(ctx, conn, id, author, expectedPost, expectedDraft)
	}
	if err != nil {
		return nil, err
	}
	return result, nil
}

// A committed publish consumes its draft. An exact retry returns that snapshot
// even if the author has subsequently published another edit.
func publishedResult(ctx context.Context, conn sqlx.SqlConn, id domain.DraftID, author domain.UserID, expectedPost, expectedDraft uint64) (*domain.PublicationResult, error) {
	rev, err := model.NewPostRevisionModel(conn).FindOneBySourceDraftId(ctx, sql.NullString{String: id.String(), Valid: true})
	if errors.Is(err, model.ErrNotFound) {
		return nil, domain.ErrDraftNotFound
	}
	if err != nil {
		return nil, err
	}
	row, err := model.NewPostModel(conn).FindOne(ctx, rev.PostId)
	if err != nil {
		return nil, err
	}
	post, err := restorePost(row)
	if err != nil {
		return nil, err
	}
	if err := post.CanManage(author); err != nil {
		return nil, err
	}
	if rev.SourceDraftVersion != expectedDraft {
		return nil, domain.ErrDraftVersionConflict
	}
	if !rev.PublishedPostVersion.Valid || uint64(rev.PublishedPostVersion.Int64) != expectedPost+1 {
		return nil, domain.ErrPostVersionConflict
	}
	revisionID, err := domain.ParseRevisionID(rev.RevisionId)
	if err != nil {
		return nil, err
	}
	return &domain.PublicationResult{PostID: post.PostID, RevisionID: revisionID, RevisionNumber: rev.RevisionNumber,
		PostVersion: uint64(rev.PublishedPostVersion.Int64), PublishedAt: rev.PublishedAt, Replayed: true}, nil
}

func publishRevisionTags(ctx context.Context, conn sqlx.SqlConn, revision *domain.PostRevision, authorID string) error {
	names, err := domain.PrepareTagNames(revision.TagNames)
	if err != nil {
		return err
	}
	// Resolve names in a deterministic order, reducing opposing lock order when
	// concurrent posts use overlapping topics in different display orders.
	ordered := append([]domain.TagName(nil), names...)
	sort.Slice(ordered, func(i, j int) bool { return ordered[i].Normalized < ordered[j].Normalized })
	resolved := make(map[string]*model.Tag, len(names))
	tags := model.NewTagModel(conn)
	for _, name := range ordered {
		id, err := uuid.NewV7()
		if err != nil {
			return err
		}
		row, err := tags.FindOrCreate(ctx, id.String(), name.Normalized, name.Display, authorID)
		if err != nil {
			return err
		}
		if row.Status != 1 {
			return domain.ErrTagUnavailable
		}
		resolved[name.Normalized] = row
	}
	refs := model.NewPostRevisionTagModel(conn)
	for i, name := range names {
		row := resolved[name.Normalized]
		if _, err := refs.Insert(ctx, &model.PostRevisionTag{
			RevisionId: revision.RevisionId.String(), TagId: row.TagId,
			TagNameSnapshot: row.DisplayName, SortOrder: uint64(i),
		}); err != nil {
			return err
		}
	}
	return nil
}

// Draft resource references must be maintained in the same transaction as its version.
// Shared row locks keep resources available until the revision references are committed.
func checkPublicationAssets(ctx context.Context, conn sqlx.SqlConn, draftID, authorID string, revision *domain.PostRevision) error {
	var refs []struct {
		AssetID       string `db:"asset_id"`
		SourceVersion uint64 `db:"source_version"`
	}
	if err := conn.QueryRowsCtx(ctx, &refs, "SELECT asset_id,source_version FROM content_asset_ref WHERE owner_type=1 AND owner_id=? AND usage_type=2", draftID); err != nil {
		return err
	}
	// Do not silently publish incomplete image references when draft persistence
	// has not maintained its projection. No document parsing is needed here.
	if uint64(len(refs)) != revision.ImageCount {
		return domain.ErrDraftContentInvalid
	}
	ids := make([]string, 0, len(refs)+1)
	for _, ref := range refs {
		if ref.SourceVersion != revision.SourceDraftVersion {
			return domain.ErrDraftContentInvalid
		}
		ids = append(ids, ref.AssetID)
	}
	if revision.Cover != nil {
		ids = append(ids, revision.Cover.AssetID.String())
	}
	unique := make(map[string]bool)
	for _, id := range ids {
		unique[id] = true
	}
	ids = ids[:0]
	for id := range unique {
		ids = append(ids, id)
	}
	if len(ids) == 0 {
		return nil
	}
	sort.Strings(ids)
	args := make([]any, len(ids))
	for i, id := range ids {
		args[i] = id
	}
	var assets []struct {
		AssetID   string       `db:"asset_id"`
		OwnerID   string       `db:"owner_id"`
		Status    uint64       `db:"status"`
		DeletedAt sql.NullTime `db:"deleted_at"`
	}
	query := "SELECT asset_id,owner_id,status,deleted_at FROM media_asset WHERE asset_id IN (" + strings.TrimSuffix(strings.Repeat("?,", len(ids)), ",") + ") ORDER BY asset_id FOR SHARE"
	if err := conn.QueryRowsCtx(ctx, &assets, query, args...); err != nil {
		return err
	}
	if len(assets) != len(ids) {
		return domain.ErrMediaAssetNotReady
	}
	for _, asset := range assets {
		if asset.OwnerID != authorID || asset.Status != 3 || asset.DeletedAt.Valid {
			return domain.ErrMediaAssetNotReady
		}
	}
	return nil
}
