package model

import (
	"context"
	"fmt"
	"github.com/zeromicro/go-zero/core/stores/sqlx"
)

var _ PostStatsModel = (*customPostStatsModel)(nil)

type (
	// PostStatsModel is an interface to be customized, add more methods here,
	// and implement the added methods in customPostStatsModel.
	PostStatsModel interface {
		postStatsModel
		withSession(session sqlx.Session) PostStatsModel
		FindByIDs(ctx context.Context, ids []string) ([]PostStats, error)
	}

	customPostStatsModel struct {
		uuidModel[PostStats]
	}
)

// NewPostStatsModel returns a model for the database table.
func NewPostStatsModel(conn sqlx.SqlConn) PostStatsModel {
	base := newPostStatsModel(conn)
	return &customPostStatsModel{uuidModel[PostStats]{
		conn: conn, table: base.table, raw: base, binaryKey: true,
		fields: func(row *PostStats) []*string { return []*string{&row.PostId} },
	}}
}

func (m *customPostStatsModel) FindByIDs(ctx context.Context, ids []string) ([]PostStats, error) {
	if len(ids) == 0 {
		return []PostStats{}, nil
	}
	marks, args := listArguments(ids)
	rows := []PostStats{}
	err := m.conn.QueryRowsCtx(ctx, &rows, fmt.Sprintf("select %s from %s where post_id in (%s)", uuidColumns.Replace(postStatsRows), m.table, uuidMarks(marks)), args...)
	return rows, err
}

func (m *customPostStatsModel) withSession(session sqlx.Session) PostStatsModel {
	return NewPostStatsModel(sqlx.NewSqlConnFromSession(session))
}
