package model

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	"github.com/zeromicro/go-zero/core/stores/sqlx"
)

var _ PostDraftModel = (*customPostDraftModel)(nil)

type (
	// PostDraftModel is an interface to be customized, add more methods here,
	// and implement the added methods in customPostDraftModel.
	PostDraftModel interface {
		postDraftModel
		withSession(session sqlx.Session) PostDraftModel
		UpdateWithVersion(ctx context.Context, post *PostDraft, version uint64) error
		FindEditForUpdate(context.Context, string) (*PostDraft, error)
		FindOneForUpdate(ctx context.Context, id string) (*PostDraft, error)
		FindUpdatedAt(ctx context.Context, id string) (time.Time, error)
	}

	customPostDraftModel struct {
		uuidModel[PostDraft]
	}
)

// NewPostDraftModel returns a model for the database table.
func NewPostDraftModel(conn sqlx.SqlConn) PostDraftModel {
	base := newPostDraftModel(conn)
	return &customPostDraftModel{uuidModel[PostDraft]{
		conn: conn, table: base.table, raw: base, binaryKey: true,
		fields: func(row *PostDraft) []*string {
			ids := []*string{&row.DraftId, &row.AuthorId}
			if row.PostId.Valid {
				ids = append(ids, &row.PostId.String)
			}
			return ids
		},
	}}
}

func (m *customPostDraftModel) FindOneByPostId(ctx context.Context, id sql.NullString) (*PostDraft, error) {
	raw, err := binaryUUID(id.String)
	if err != nil {
		return nil, err
	}
	return m.decode(newPostDraftModel(m.conn).FindOneByPostId(ctx, sql.NullString{String: raw, Valid: true}))
}

func (m *customPostDraftModel) FindUpdatedAt(ctx context.Context, id string) (time.Time, error) {
	var row struct {
		UpdatedAt time.Time `db:"updated_at"`
	}
	err := m.conn.QueryRowCtx(ctx, &row, fmt.Sprintf("select updated_at from %s where draft_id=UUID_TO_BIN(?)", m.table), id)
	return row.UpdatedAt, err
}

func (m *customPostDraftModel) withSession(session sqlx.Session) PostDraftModel {
	return NewPostDraftModel(sqlx.NewSqlConnFromSession(session))
}

func (m *customPostDraftModel) UpdateWithVersion(ctx context.Context, post *PostDraft, version uint64) error {
	query := fmt.Sprintf(
		`update %s set draft_version=draft_version+1, visibility=?,title=?, summary=?, cover_asset_id=?, cover_focus_x=?, cover_focus_y=?, cover_crop_style=?, document_id=?, tag_names_json=?, block_count=?, image_count=? where draft_id=UUID_TO_BIN(?) and author_id=UUID_TO_BIN(?) and draft_version=?`,
		m.table,
	)
	result, err := m.conn.ExecCtx(
		ctx,
		query,
		post.Visibility,
		post.Title,
		post.Summary,
		post.CoverAssetId,
		post.CoverFocusX,
		post.CoverFocusY,
		post.CoverCropStyle,
		post.DocumentId,
		post.TagNamesJson,
		post.BlockCount,
		post.ImageCount,
		post.DraftId, post.AuthorId,
		version,
	)
	if err != nil {
		return err
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if affected == 0 {
		return ErrVersionConflict
	}
	return nil
}

func (m *customPostDraftModel) FindOneForUpdate(ctx context.Context, id string) (*PostDraft, error) {
	var row PostDraft
	query := fmt.Sprintf("select %s from %s where draft_id=UUID_TO_BIN(?) for update", uuidColumns.Replace(postDraftRows), m.table)
	if err := m.conn.QueryRowCtx(ctx, &row, query, id); err != nil {
		return nil, err
	}
	return &row, nil
}

func (m *customPostDraftModel) FindEditForUpdate(ctx context.Context, id string) (*PostDraft, error) {
	var row PostDraft
	query := fmt.Sprintf("select %s from %s where post_id=UUID_TO_BIN(?) for update", uuidColumns.Replace(postDraftRows), m.table)
	if err := m.conn.QueryRowCtx(ctx, &row, query, id); err != nil {
		return nil, err
	}
	return &row, nil
}
