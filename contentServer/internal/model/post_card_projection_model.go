package model

import (
	"context"
	"fmt"
	"github.com/zeromicro/go-zero/core/stores/sqlx"
	"time"
)

var _ PostCardProjectionModel = (*customPostCardProjectionModel)(nil)

type (
	// PostCardProjectionModel is an interface to be customized, add more methods here,
	// and implement the added methods in customPostCardProjectionModel.
	PostCardProjectionModel interface {
		postCardProjectionModel
		withSession(session sqlx.Session) PostCardProjectionModel
		FindPublicPage(ctx context.Context, before time.Time, beforeID string, limit int) ([]PostCardProjection, error)
		FindPublicByIDs(ctx context.Context, ids []string, byRevision bool) ([]PostCardProjection, error)
		UpdateVisibility(ctx context.Context, postID string, visibility, version uint64) error
	}

	customPostCardProjectionModel struct {
		uuidModel[PostCardProjection]
	}
)

// NewPostCardProjectionModel returns a model for the database table.
func NewPostCardProjectionModel(conn sqlx.SqlConn) PostCardProjectionModel {
	base := newPostCardProjectionModel(conn)
	return &customPostCardProjectionModel{uuidModel[PostCardProjection]{
		conn: conn, table: base.table, raw: base, binaryKey: true,
		fields: func(row *PostCardProjection) []*string { return []*string{&row.PostId, &row.AuthorId} },
	}}
}

func (m *customPostCardProjectionModel) FindPublicPage(ctx context.Context, before time.Time, beforeID string, limit int) ([]PostCardProjection, error) {
	query := fmt.Sprintf("select %s from %s where visibility=1 and availability_status=1", uuidColumns.Replace(postCardProjectionRows), m.table)
	args := []any{}
	if beforeID != "" {
		query += " and (published_at<? or (published_at=? and post_id<UUID_TO_BIN(?)))"
		args = append(args, before, before, beforeID)
	}
	query += " order by published_at desc,post_card_projection.post_id desc limit ?"
	args = append(args, limit)
	rows := []PostCardProjection{}
	err := m.conn.QueryRowsCtx(ctx, &rows, query, args...)
	return rows, err
}

func (m *customPostCardProjectionModel) FindPublicByIDs(ctx context.Context, ids []string, byRevision bool) ([]PostCardProjection, error) {
	if len(ids) == 0 {
		return []PostCardProjection{}, nil
	}
	column := "post_id"
	if byRevision {
		column = "revision_id"
	}
	marks, args := listArguments(ids)
	if !byRevision {
		marks = uuidMarks(marks)
	}
	query := fmt.Sprintf("select %s from %s where %s in (%s) and visibility=1 and availability_status=1", uuidColumns.Replace(postCardProjectionRows), m.table, column, marks)
	rows := []PostCardProjection{}
	err := m.conn.QueryRowsCtx(ctx, &rows, query, args...)
	return rows, err
}

func (m *customPostCardProjectionModel) UpdateVisibility(ctx context.Context, postID string, visibility, version uint64) error {
	_, err := m.conn.ExecCtx(ctx, fmt.Sprintf("update %s set visibility=?,source_post_version=? where post_id=UUID_TO_BIN(?)", m.table), visibility, version, postID)
	return err
}

func (m *customPostCardProjectionModel) withSession(session sqlx.Session) PostCardProjectionModel {
	return NewPostCardProjectionModel(sqlx.NewSqlConnFromSession(session))
}
