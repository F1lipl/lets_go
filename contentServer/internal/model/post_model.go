package model

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	"github.com/zeromicro/go-zero/core/stores/sqlx"
)

var _ PostModel = (*customPostModel)(nil)

type (
	// PostModel is an interface to be customized, add more methods here,
	// and implement the added methods in customPostModel.
	PostModel interface {
		postModel
		withSession(session sqlx.Session) PostModel
		FindOneForUpdate(ctx context.Context, postID string) (*Post, error)
		FindByAuthor(ctx context.Context, authorID string, status uint64, before time.Time, beforeID string, limit int) ([]Post, error)
		UpdateVisibility(ctx context.Context, postID string, version, visibility uint64, updatedAt time.Time) (sql.Result, error)
		UpdateForDelete(
			ctx context.Context,
			authorID string,
			postID string,
			expectedVersion uint64,
			deletedAt time.Time,
		) (sql.Result, error)
	}

	customPostModel struct {
		*defaultPostModel
	}
)

// NewPostModel returns a model for the database table.
func NewPostModel(conn sqlx.SqlConn) PostModel {
	return &customPostModel{
		defaultPostModel: newPostModel(conn),
	}
}

func (m *customPostModel) FindByAuthor(ctx context.Context, authorID string, status uint64, before time.Time, beforeID string, limit int) ([]Post, error) {
	query := fmt.Sprintf("select %s from %s where author_id=? and lifecycle_status in (1,3) and deleted_at is null", postRows, m.table)
	args := []any{authorID}
	if status != 0 {
		query += " and lifecycle_status=?"
		args = append(args, status)
	}
	if beforeID != "" {
		query += " and (created_at<? or (created_at=? and post_id<?))"
		args = append(args, before, before, beforeID)
	}
	query += " order by created_at desc,post_id desc limit ?"
	args = append(args, limit)
	rows := []Post{}
	err := m.conn.QueryRowsCtx(ctx, &rows, query, args...)
	return rows, err
}

func (m *customPostModel) UpdateVisibility(ctx context.Context, postID string, version, visibility uint64, updatedAt time.Time) (sql.Result, error) {
	query := fmt.Sprintf("update %s set visibility=?,post_version=post_version+1,updated_at=? where post_id=? and post_version=? and lifecycle_status in (1,3) and deleted_at is null", m.table)
	return m.conn.ExecCtx(ctx, query, visibility, updatedAt, postID, version)
}

func (m *customPostModel) withSession(session sqlx.Session) PostModel {
	return NewPostModel(sqlx.NewSqlConnFromSession(session))
}

func (m *customPostModel) FindOneForUpdate(ctx context.Context, postID string) (*Post, error) {
	query := fmt.Sprintf("select %s from %s where post_id=? limit 1 for update", postRows, m.table)
	var row Post
	if err := m.conn.QueryRowCtx(ctx, &row, query, postID); err != nil {
		if err == sqlx.ErrNotFound {
			return nil, ErrNotFound
		}
		return nil, err
	}
	return &row, nil
}

func (m *customPostModel) UpdateForDelete(
	ctx context.Context,
	authorID string,
	postID string,
	expectedVersion uint64,
	deletedAt time.Time,
) (sql.Result, error) {
	query := fmt.Sprintf(`
        UPDATE %s
        SET lifecycle_status = ?,
            deleted_at = ?,
            updated_at = ?,
            post_version = post_version + 1
        WHERE post_id = ?
          AND author_id = ?
          AND post_version = ?
          AND lifecycle_status <> ?
          AND deleted_at IS NULL
    `, m.table)

	return m.conn.ExecCtx(
		ctx,
		query,
		uint64(4),
		deletedAt,
		deletedAt,
		postID,
		authorID,
		expectedVersion,
		uint64(4),
	)
}
