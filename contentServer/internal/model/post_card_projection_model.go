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
		*defaultPostCardProjectionModel
	}
)

// NewPostCardProjectionModel returns a model for the database table.
func NewPostCardProjectionModel(conn sqlx.SqlConn) PostCardProjectionModel {
	return &customPostCardProjectionModel{
		defaultPostCardProjectionModel: newPostCardProjectionModel(conn),
	}
}

func (m *customPostCardProjectionModel) FindPublicPage(ctx context.Context, before time.Time, beforeID string, limit int) ([]PostCardProjection, error) {
	query := fmt.Sprintf("select %s from %s where visibility=1 and availability_status=1", postCardProjectionRows, m.table)
	args := []any{}
	if beforeID != "" {
		query += " and (published_at<? or (published_at=? and post_id<?))"
		args = append(args, before, before, beforeID)
	}
	query += " order by published_at desc,post_id desc limit ?"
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
	query := fmt.Sprintf("select %s from %s where %s in (%s) and visibility=1 and availability_status=1", postCardProjectionRows, m.table, column, marks)
	rows := []PostCardProjection{}
	err := m.conn.QueryRowsCtx(ctx, &rows, query, args...)
	return rows, err
}

func (m *customPostCardProjectionModel) UpdateVisibility(ctx context.Context, postID string, visibility, version uint64) error {
	_, err := m.conn.ExecCtx(ctx, fmt.Sprintf("update %s set visibility=?,source_post_version=? where post_id=?", m.table), visibility, version, postID)
	return err
}

func (m *customPostCardProjectionModel) withSession(session sqlx.Session) PostCardProjectionModel {
	return NewPostCardProjectionModel(sqlx.NewSqlConnFromSession(session))
}
