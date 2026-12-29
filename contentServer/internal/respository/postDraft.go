package respository

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"sort"

	"contentserver/internal/domain"
	"contentserver/internal/model"

	"github.com/zeromicro/go-zero/core/stores/sqlx"
)

var _ domain.DraftRepositoryInterface = (*DraftRepository)(nil)

type DraftRepository struct{}

func NewDraftRepository() *DraftRepository { return &DraftRepository{} }

func (r *DraftRepository) FindDraft(ctx context.Context, conn sqlx.SqlConn, id domain.DraftID) (*domain.PostDraft, error) {
	row, err := model.NewPostDraftModel(conn).FindOne(ctx, id.String())
	if errors.Is(err, model.ErrNotFound) {
		return nil, domain.ErrDraftNotFound
	}
	if err != nil {
		return nil, err
	}
	return restoreDraft(row)
}

// draftRow only maps an already validated domain value to the storage shape.
func draftRow(draft *domain.PostDraft) (*model.PostDraft, error) {
	tagsJSON, err := json.Marshal(draft.TagNames)
	if err != nil {
		return nil, err
	}
	row := &model.PostDraft{
		DraftId: draft.DraftID.String(), AuthorId: draft.AuthorID.String(), Visibility: uint64(draft.Visibility),
		DraftVersion: draft.Version,
		Title:        draft.Title,
		Summary:      draft.Summary,
		DocumentId:   draft.DocumentID,
		TagNamesJson: string(tagsJSON),
		BlockCount:   draft.BlockCount,
		ImageCount:   draft.ImageCount,
	}
	if !draft.PostID.IsZero() {
		row.PostId = sql.NullString{String: draft.PostID.String(), Valid: true}
		row.BaseRevisionId = sql.NullString{String: draft.BaseRevisionID.String(), Valid: true}
	}
	if draft.Cover != nil {
		row.CoverAssetId = sql.NullString{String: draft.Cover.AssetID.String(), Valid: true}
		row.CoverFocusX = sql.NullFloat64{Float64: draft.Cover.FocusX, Valid: true}
		row.CoverFocusY = sql.NullFloat64{Float64: draft.Cover.FocusY, Valid: true}
		row.CoverCropStyle = draft.Cover.CropStyle
	}
	return row, nil
}

func (r *DraftRepository) CreateDraft(ctx context.Context, conn sqlx.SqlConn, draft *domain.PostDraft) error {
	if draft == nil || draft.DraftID.IsZero() || draft.AuthorID.IsZero() || draft.Version != 1 ||
		!draft.PostID.IsZero() || !draft.BaseRevisionID.IsZero() || !domain.ValidDocumentID(draft.DocumentID) ||
		draft.ImageCount != uint64(len(draft.AssetRefs)) {
		return domain.ErrDraftContentInvalid
	}
	row, err := draftRow(draft)
	if err != nil {
		return err
	}
	return conn.TransactCtx(ctx, func(ctx context.Context, session sqlx.Session) error {
		tx := sqlx.NewSqlConnFromSession(session)
		if err := validateDraftAssets(ctx, tx, draft, draft.AuthorID); err != nil {
			return err
		}
		drafts := model.NewPostDraftModel(tx)
		if _, err := drafts.Insert(ctx, row); err != nil {
			return err
		}
		if err := replaceDraftRefs(ctx, tx, draft); err != nil {
			return err
		}
		stored, err := drafts.FindOne(ctx, row.DraftId)
		if err != nil {
			return err
		}
		draft.CreatedAt, draft.UpdatedAt = stored.CreatedAt, stored.UpdatedAt
		return nil
	})
}

// The conditional update serializes saves with publication and discard.
func (r *DraftRepository) SavePostDraft(ctx context.Context, conn sqlx.SqlConn, draft *domain.PostDraft) error {
	if draft == nil || draft.Version < 2 || !domain.ValidDocumentID(draft.DocumentID) ||
		draft.ImageCount != uint64(len(draft.AssetRefs)) {
		return domain.ErrDraftContentInvalid
	}
	row, err := draftRow(draft)
	if err != nil {
		return err
	}
	return conn.TransactCtx(ctx, func(ctx context.Context, session sqlx.Session) error {
		tx := sqlx.NewSqlConnFromSession(session)
		drafts := model.NewPostDraftModel(tx)
		if err := validateDraftAssets(ctx, tx, draft, draft.AuthorID); err != nil {
			return err
		}
		if err := drafts.UpdateWithVersion(ctx, row, draft.Version-1); err != nil {
			if errors.Is(err, model.ErrVersionConflict) {
				return domain.ErrDraftVersionConflict
			}
			return err
		}
		if err := replaceDraftRefs(ctx, tx, draft); err != nil {
			return err
		}
		at, err := drafts.FindUpdatedAt(ctx, row.DraftId)
		draft.UpdatedAt = at
		return err
	})
}

// EditPost resumes an existing draft or copies the published snapshot once.
// Lock the post before its draft, as in publish and delete.
func (r *PostRepository) EditPost(ctx context.Context, conn sqlx.SqlConn, id domain.PostID, author domain.UserID, expected uint64) (*domain.PostDraft, error) {
	var draft *domain.PostDraft
	err := conn.TransactCtx(ctx, func(ctx context.Context, session sqlx.Session) error {
		tx := sqlx.NewSqlConnFromSession(session)
		row, err := model.NewPostModel(tx).FindOneForUpdate(ctx, id.String())
		if errors.Is(err, model.ErrNotFound) {
			return domain.ErrPostNotFound
		}
		if err != nil {
			return err
		}
		post, err := restorePost(row)
		if err != nil {
			return err
		}
		if err := post.CanManage(author); err != nil {
			return err
		}
		if post.Version != expected {
			return domain.ErrPostVersionConflict
		}
		if post.PublishedRevisionID == nil {
			return domain.ErrPostNotPublished
		}
		drafts := model.NewPostDraftModel(tx)
		existing, err := drafts.FindEditForUpdate(ctx, id.String())
		if err == nil {
			if existing.AuthorId != author.String() {
				return domain.ErrDraftPostMismatch
			}
			draft, err = restoreDraft(existing)
			return err
		}
		if !errors.Is(err, model.ErrNotFound) {
			return err
		}
		rev, err := r.FindRevision(ctx, tx, *post.PublishedRevisionID)
		if err != nil {
			return err
		}
		if !rev.BelongsTo(id) {
			return domain.ErrDraftPostMismatch
		}
		tags, err := r.FindTags(ctx, tx, rev.RevisionId)
		if err != nil {
			return err
		}
		draftID, err := domain.NewDraftID()
		if err != nil {
			return err
		}
		draft = &domain.PostDraft{DraftID: draftID, AuthorID: author, Visibility: post.Visibility, PostID: id, BaseRevisionID: rev.RevisionId,
			Version: 1, Title: rev.Title, Summary: rev.Summary, Cover: rev.Cover, DocumentID: rev.DocumentID,
			ImageCount: rev.ImageCount, BlockCount: rev.BlockCount, TagNames: make([]string, 0, len(tags))}
		for _, tag := range tags {
			draft.TagNames = append(draft.TagNames, tag.Name)
		}
		data, err := draftRow(draft)
		if err != nil {
			return err
		}
		if _, err = drafts.Insert(ctx, data); err != nil {
			return err
		}
		if _, err = tx.ExecCtx(ctx, `INSERT INTO content_asset_ref
            (owner_type,owner_id,usage_type,block_id,asset_id,sort_order,source_version)
            SELECT 1,?,usage_type,block_id,asset_id,sort_order,1 FROM content_asset_ref
            WHERE owner_type=2 AND owner_id=?`, draftID.String(), rev.RevisionId.String()); err != nil {
			return err
		}
		stored, err := drafts.FindOne(ctx, data.DraftId)
		if err != nil {
			return err
		}
		draft.CreatedAt, draft.UpdatedAt = stored.CreatedAt, stored.UpdatedAt
		return nil
	})
	if err != nil {
		return nil, err
	}
	return draft, nil
}

func (r *DraftRepository) DiscardDraft(ctx context.Context, conn sqlx.SqlConn, id domain.DraftID, author domain.UserID, version uint64) error {
	return conn.TransactCtx(ctx, func(ctx context.Context, session sqlx.Session) error {
		tx := sqlx.NewSqlConnFromSession(session)
		row, err := model.NewPostDraftModel(tx).FindOneForUpdate(ctx, id.String())
		if errors.Is(err, model.ErrNotFound) {
			return domain.ErrDraftNotFound
		}
		if err != nil {
			return err
		}
		if row.AuthorId != author.String() {
			return domain.ErrPostOperationNotAllowed
		}
		if row.DraftVersion != version {
			return domain.ErrDraftVersionConflict
		}
		return removeDraft(ctx, tx, row.DraftId)
	})
}

func discardPostEdit(ctx context.Context, tx sqlx.SqlConn, postID domain.PostID) error {
	row, err := model.NewPostDraftModel(tx).FindEditForUpdate(ctx, postID.String())
	if errors.Is(err, model.ErrNotFound) {
		return nil
	}
	if err != nil {
		return err
	}
	return removeDraft(ctx, tx, row.DraftId)
}

func removeDraft(ctx context.Context, tx sqlx.SqlConn, id string) error {
	if err := model.NewContentAssetRefModel(tx).DeleteByOwner(ctx, 1, id); err != nil {
		return err
	}
	return model.NewPostDraftModel(tx).Delete(ctx, id)
}

func validateDraftAssets(ctx context.Context, conn sqlx.SqlConn, draft *domain.PostDraft, authorID domain.UserID) error {
	ids := draft.ReferencedAssetIDs()
	if len(ids) == 0 {
		return nil
	}
	ordered := make([]string, 0, len(ids))
	for _, id := range ids {
		ordered = append(ordered, id.String())
	}
	sort.Strings(ordered)
	rows, err := model.NewMediaAssetModel(conn).FindByIDsForShare(ctx, ordered)
	if err != nil {
		return err
	}
	states := make([]domain.DraftMediaAssetState, 0, len(rows))
	for _, row := range rows {
		id, err := domain.ParseAssetID(row.AssetId)
		if err != nil {
			return err
		}
		owner, err := domain.ParseUserID(row.OwnerId)
		if err != nil {
			return err
		}
		states = append(states, domain.DraftMediaAssetState{
			ID: id, OwnerID: owner, Status: row.Status, IsDeleted: row.DeletedAt.Valid,
		})
	}
	return draft.ValidateAssetStates(authorID, states)
}

func replaceDraftRefs(ctx context.Context, conn sqlx.SqlConn, draft *domain.PostDraft) error {
	refs := model.NewContentAssetRefModel(conn)
	if err := refs.DeleteByOwner(ctx, 1, draft.DraftID.String()); err != nil {
		return err
	}
	if draft.Cover != nil {
		if _, err := refs.Insert(ctx, &model.ContentAssetRef{
			OwnerType: 1, OwnerId: draft.DraftID.String(), UsageType: 1,
			AssetId: draft.Cover.AssetID.String(), SourceVersion: draft.Version,
		}); err != nil {
			return err
		}
	}
	for _, ref := range draft.AssetRefs {
		if _, err := refs.Insert(ctx, &model.ContentAssetRef{
			OwnerType: 1, OwnerId: draft.DraftID.String(), UsageType: 2,
			BlockId: ref.BlockID, AssetId: ref.AssetID.String(), SortOrder: ref.SortOrder,
			SourceVersion: draft.Version,
		}); err != nil {
			return err
		}
	}
	return nil
}
