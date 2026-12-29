package model

import (
	"context"
	"database/sql"
	"github.com/zeromicro/go-zero/core/stores/sqlx"
	"time"
)

type CreatorSummary struct {
	PostID         sql.NullString  `db:"post_id"`
	DraftID        sql.NullString  `db:"draft_id"`
	Title          string          `db:"title"`
	Summary        string          `db:"summary"`
	CoverAssetID   sql.NullString  `db:"cover_asset_id"`
	CoverFocusX    sql.NullFloat64 `db:"cover_focus_x"`
	CoverFocusY    sql.NullFloat64 `db:"cover_focus_y"`
	CoverCropStyle string          `db:"cover_crop_style"`
	Visibility     uint64          `db:"visibility"`
	PostVersion    uint64          `db:"post_version"`
	DraftVersion   uint64          `db:"draft_version"`
	RevisionID     sql.NullString  `db:"published_revision_id"`
	PublishedAt    sql.NullTime    `db:"last_published_at"`
	UpdatedAt      time.Time       `db:"updated_at"`
	CursorAt       time.Time       `db:"cursor_at"`
}

// A published card always comes from its current revision, even during editing.
func ListPublishedByAuthor(ctx context.Context, conn sqlx.SqlConn, author string, before time.Time, id string, limit int) ([]CreatorSummary, error) {
	query := `SELECT BIN_TO_UUID(p.post_id) AS post_id,BIN_TO_UUID(d.draft_id) AS draft_id,
       r.title,r.summary,r.cover_asset_id,r.cover_focus_x,r.cover_focus_y,r.cover_crop_style,
       p.visibility,p.post_version,COALESCE(d.draft_version,0) AS draft_version,
       p.published_revision_id,p.last_published_at,p.updated_at,p.created_at AS cursor_at
       FROM post p JOIN post_revision r ON r.revision_id=p.published_revision_id AND r.post_id=p.post_id
       LEFT JOIN post_draft d ON d.post_id=p.post_id AND d.author_id=p.author_id
       WHERE p.author_id=UUID_TO_BIN(?) AND p.lifecycle_status=3 AND p.deleted_at IS NULL`
	args := []any{author}
	if id != "" {
		query += " AND (p.created_at<? OR (p.created_at=? AND p.post_id<UUID_TO_BIN(?)))"
		args = append(args, before, before, id)
	}
	query += " ORDER BY p.created_at DESC,p.post_id DESC LIMIT ?"
	var rows []CreatorSummary
	err := conn.QueryRowsCtx(ctx, &rows, query, append(args, limit)...)
	return rows, err
}

func ListDraftsByAuthor(ctx context.Context, conn sqlx.SqlConn, author string, before time.Time, id string, limit int) ([]CreatorSummary, error) {
	query := `SELECT BIN_TO_UUID(d.post_id) AS post_id,BIN_TO_UUID(d.draft_id) AS draft_id,
       d.title,d.summary,d.cover_asset_id,d.cover_focus_x,d.cover_focus_y,d.cover_crop_style,
       COALESCE(p.visibility,d.visibility) AS visibility,COALESCE(p.post_version,0) AS post_version,
       d.draft_version,p.published_revision_id,p.last_published_at,d.updated_at,d.updated_at AS cursor_at
       FROM post_draft d LEFT JOIN post p ON p.post_id=d.post_id AND p.author_id=d.author_id
       WHERE d.author_id=UUID_TO_BIN(?) AND (d.post_id IS NULL OR (p.lifecycle_status=3 AND p.deleted_at IS NULL))`
	args := []any{author}
	if id != "" {
		query += " AND (d.updated_at<? OR (d.updated_at=? AND d.draft_id<UUID_TO_BIN(?)))"
		args = append(args, before, before, id)
	}
	query += " ORDER BY d.updated_at DESC,d.draft_id DESC LIMIT ?"
	var rows []CreatorSummary
	err := conn.QueryRowsCtx(ctx, &rows, query, append(args, limit)...)
	return rows, err
}
