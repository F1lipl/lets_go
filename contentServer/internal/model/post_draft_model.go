package model

import (
	"context"
	"database/sql"
	"errors"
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
		SelectForUpdate(ctx context.Context, id string, version uint64) (*PostDraft, error)
		FindOneForUpdate(ctx context.Context, id string) (*PostDraft, error)
		FindVersionForUpdate(ctx context.Context, id string) (uint64, error)
		FindUpdatedAt(ctx context.Context, id string) (time.Time, error)
		FindSummaries(ctx context.Context, ids []string) ([]PostDraftSummary, error)
	}

	customPostDraftModel struct {
		*defaultPostDraftModel
	}
)

type PostDraftSummary struct {
	PostId         string          `db:"post_id"`
	DraftVersion   uint64          `db:"draft_version"`
	Title          string          `db:"title"`
	Summary        string          `db:"summary"`
	CoverAssetId   sql.NullString  `db:"cover_asset_id"`
	CoverFocusX    sql.NullFloat64 `db:"cover_focus_x"`
	CoverFocusY    sql.NullFloat64 `db:"cover_focus_y"`
	CoverCropStyle string          `db:"cover_crop_style"`
	UpdatedAt      time.Time       `db:"updated_at"`
}

func (m *customPostDraftModel) FindSummaries(ctx context.Context, ids []string) ([]PostDraftSummary, error) {
	if len(ids) == 0 {
		return []PostDraftSummary{}, nil
	}
	marks, args := listArguments(ids)
	query := fmt.Sprintf("select post_id,draft_version,title,summary,cover_asset_id,cover_focus_x,cover_focus_y,cover_crop_style,updated_at from %s where post_id in (%s)", m.table, marks)
	rows := []PostDraftSummary{}
	err := m.conn.QueryRowsCtx(ctx, &rows, query, args...)
	return rows, err
}

// NewPostDraftModel returns a model for the database table.
func NewPostDraftModel(conn sqlx.SqlConn) PostDraftModel {
	return &customPostDraftModel{
		defaultPostDraftModel: newPostDraftModel(conn),
	}
}

func (m *customPostDraftModel) FindVersionForUpdate(ctx context.Context, id string) (uint64, error) {
	var row struct {
		Version uint64 `db:"draft_version"`
	}
	err := m.conn.QueryRowCtx(ctx, &row, fmt.Sprintf("select draft_version from %s where post_id=? for update", m.table), id)
	if errors.Is(err, sqlx.ErrNotFound) {
		return 0, ErrNotFound
	}
	return row.Version, err
}

func (m *customPostDraftModel) FindUpdatedAt(ctx context.Context, id string) (time.Time, error) {
	var row struct {
		UpdatedAt time.Time `db:"updated_at"`
	}
	err := m.conn.QueryRowCtx(ctx, &row, fmt.Sprintf("select updated_at from %s where post_id=?", m.table), id)
	return row.UpdatedAt, err
}

func (m *customPostDraftModel) withSession(session sqlx.Session) PostDraftModel {
	return NewPostDraftModel(sqlx.NewSqlConnFromSession(session))
}

func (m *customPostDraftModel) UpdateWithVersion(ctx context.Context, post *PostDraft, version uint64) error {
	query := fmt.Sprintf(
		`update %s set draft_version=draft_version+1, title=?, summary=?, cover_asset_id=?, cover_focus_x=?, cover_focus_y=?, cover_crop_style=?, document_schema_version=?, document_json=?, tag_names_json=?, plain_text=?, block_count=?, image_count=? where post_id=? and draft_version=?`,
		m.table,
	)
	result, err := m.conn.ExecCtx(
		ctx,
		query,
		post.Title,
		post.Summary,
		post.CoverAssetId,
		post.CoverFocusX,
		post.CoverFocusY,
		post.CoverCropStyle,
		post.DocumentSchemaVersion,
		post.DocumentJson,
		post.TagNamesJson,
		post.PlainText,
		post.BlockCount,
		post.ImageCount,
		post.PostId,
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

func (m *customPostDraftModel) SelectForUpdate(ctx context.Context, id string, version uint64) (*PostDraft, error) {
	query := fmt.Sprintf(
		`select * from %s where post_id=? AND draft_version=? for update`, m.table,
	)
	var resp PostDraft
	err := m.conn.QueryRowCtx(ctx, &resp, query, id, version)
	switch {
	case err == nil:
		return &resp, nil
	case errors.Is(err, sqlx.ErrNotFound):
		return nil, ErrNotFound
	default:
		return nil, err
	}

}

func (m *customPostDraftModel) FindOneForUpdate(ctx context.Context, id string) (*PostDraft, error) {
	var row PostDraft
	query := fmt.Sprintf("select %s from %s where post_id=? for update", postDraftRows, m.table)
	if err := m.conn.QueryRowCtx(ctx, &row, query, id); err != nil {
		return nil, err
	}
	return &row, nil
}
