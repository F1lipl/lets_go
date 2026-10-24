package model

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	"github.com/zeromicro/go-zero/core/stores/sqlx"
)

type PostRevisionTag struct {
	RevisionId      string    `db:"revision_id"`
	TagId           string    `db:"tag_id"`
	TagNameSnapshot string    `db:"tag_name_snapshot"`
	SortOrder       uint64    `db:"sort_order"`
	CreatedAt       time.Time `db:"created_at"`
}

type PostRevisionTagModel interface {
	Insert(ctx context.Context, data *PostRevisionTag) (sql.Result, error)
	FindByRevisionId(ctx context.Context, revisionId string) ([]PostRevisionTag, error)
	FindByRevisionIDs(ctx context.Context, ids []string) ([]PostRevisionTag, error)
	FindRevisionKeysByTag(ctx context.Context, tagID string, before time.Time, beforeID string, limit int) ([]PostTagRevisionKey, error)
	withSession(session sqlx.Session) PostRevisionTagModel
}

func (m *defaultPostRevisionTagModel) FindByRevisionIDs(ctx context.Context, ids []string) ([]PostRevisionTag, error) {
	if len(ids) == 0 {
		return []PostRevisionTag{}, nil
	}
	marks, args := listArguments(ids)
	rows := []PostRevisionTag{}
	query := fmt.Sprintf("select revision_id,tag_id,tag_name_snapshot,sort_order,created_at from %s where revision_id in (%s) order by revision_id,sort_order", m.table, marks)
	err := m.conn.QueryRowsCtx(ctx, &rows, query, args...)
	return rows, err
}

type PostTagRevisionKey struct {
	ID        string    `db:"revision_id"`
	CreatedAt time.Time `db:"created_at"`
}

func (m *defaultPostRevisionTagModel) FindRevisionKeysByTag(ctx context.Context, tagID string, before time.Time, beforeID string, limit int) ([]PostTagRevisionKey, error) {
	query := fmt.Sprintf("select revision_id,created_at from %s where tag_id=?", m.table)
	args := []any{tagID}
	if beforeID != "" {
		query += " and (created_at<? or (created_at=? and revision_id<?))"
		args = append(args, before, before, beforeID)
	}
	query += " order by created_at desc,revision_id desc limit ?"
	args = append(args, limit)
	rows := []PostTagRevisionKey{}
	if err := m.conn.QueryRowsCtx(ctx, &rows, query, args...); err != nil {
		return nil, err
	}
	return rows, nil
}

type defaultPostRevisionTagModel struct {
	conn  sqlx.SqlConn
	table string
}

func NewPostRevisionTagModel(conn sqlx.SqlConn) PostRevisionTagModel {
	return &defaultPostRevisionTagModel{
		conn:  conn,
		table: "`post_revision_tag`",
	}
}

func (m *defaultPostRevisionTagModel) Insert(ctx context.Context, data *PostRevisionTag) (sql.Result, error) {
	query := fmt.Sprintf("insert into %s (`revision_id`,`tag_id`,`tag_name_snapshot`,`sort_order`) values (?,?,?,?)", m.table)
	return m.conn.ExecCtx(ctx, query, data.RevisionId, data.TagId, data.TagNameSnapshot, data.SortOrder)
}

func (m *defaultPostRevisionTagModel) FindByRevisionId(ctx context.Context, revisionId string) ([]PostRevisionTag, error) {
	query := fmt.Sprintf("select `revision_id`,`tag_id`,`tag_name_snapshot`,`sort_order`,`created_at` from %s where `revision_id` = ? order by `sort_order`", m.table)
	var rows []PostRevisionTag
	if err := m.conn.QueryRowsCtx(ctx, &rows, query, revisionId); err != nil {
		return nil, err
	}
	return rows, nil
}

func (m *defaultPostRevisionTagModel) withSession(session sqlx.Session) PostRevisionTagModel {
	return NewPostRevisionTagModel(sqlx.NewSqlConnFromSession(session))
}
