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
		uuidModel[Post]
	}
)

// NewPostModel returns a model for the database table.
func NewPostModel(conn sqlx.SqlConn) PostModel {
	base := newPostModel(conn)
	return &customPostModel{uuidModel[Post]{
		conn: conn, table: base.table, raw: base, binaryKey: true,
		fields: func(row *Post) []*string { return []*string{&row.PostId, &row.AuthorId} },
	}}
}

func (m *customPostModel) UpdateVisibility(ctx context.Context, postID string, version, visibility uint64, updatedAt time.Time) (sql.Result, error) {
	query := fmt.Sprintf("update %s set visibility=?,post_version=post_version+1,updated_at=? where post_id=UUID_TO_BIN(?) and post_version=? and lifecycle_status=3 and deleted_at is null", m.table)
	return m.conn.ExecCtx(ctx, query, visibility, updatedAt, postID, version)
}

func (m *customPostModel) withSession(session sqlx.Session) PostModel {
	return NewPostModel(sqlx.NewSqlConnFromSession(session))
}

func (m *customPostModel) FindOneForUpdate(ctx context.Context, postID string) (*Post, error) {
	query := fmt.Sprintf("select %s from %s where post_id=UUID_TO_BIN(?) limit 1 for update", uuidColumns.Replace(postRows), m.table)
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
        WHERE post_id = UUID_TO_BIN(?)
          AND author_id = UUID_TO_BIN(?)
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
