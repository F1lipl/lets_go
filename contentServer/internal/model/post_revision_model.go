package model

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	"github.com/zeromicro/go-zero/core/stores/sqlx"
)

var _ PostRevisionModel = (*customPostRevisionModel)(nil)

type (
	// PostRevisionModel is an interface to be customized, add more methods here,
	// and implement the added methods in customPostRevisionModel.
	PostRevisionModel interface {
		postRevisionModel
		withSession(session sqlx.Session) PostRevisionModel
		FindCardSnapshot(ctx context.Context, revisionID string) (*PostRevisionCardSnapshot, error)
	}

	customPostRevisionModel struct {
		uuidModel[PostRevision]
	}
)

func (m *customPostRevisionModel) FindOneBySourceDraftId(ctx context.Context, id sql.NullString) (*PostRevision, error) {
	raw, err := binaryUUID(id.String)
	if err != nil {
		return nil, err
	}
	return m.decode(newPostRevisionModel(m.conn).FindOneBySourceDraftId(ctx, sql.NullString{String: raw, Valid: true}))
}

// PostRevisionCardSnapshot loads card fields without fetching the document from Kvrocks.
type PostRevisionCardSnapshot struct {
	RevisionID   string         `db:"revision_id"`
	PostID       string         `db:"post_id"`
	Title        string         `db:"title"`
	Summary      string         `db:"summary"`
	CoverAssetID sql.NullString `db:"cover_asset_id"`
	PublishedAt  time.Time      `db:"published_at"`
}

// NewPostRevisionModel returns a model for the database table.
func NewPostRevisionModel(conn sqlx.SqlConn) PostRevisionModel {
	base := newPostRevisionModel(conn)
	return &customPostRevisionModel{uuidModel[PostRevision]{
		conn: conn, table: base.table, raw: base, binaryKey: false,
		fields: func(row *PostRevision) []*string {
			ids := []*string{&row.PostId}
			if row.SourceDraftId.Valid {
				ids = append(ids, &row.SourceDraftId.String)
			}
			return ids
		},
	}}
}

func (m *customPostRevisionModel) withSession(session sqlx.Session) PostRevisionModel {
	return NewPostRevisionModel(sqlx.NewSqlConnFromSession(session))
}

func (m *customPostRevisionModel) FindCardSnapshot(ctx context.Context, revisionID string) (*PostRevisionCardSnapshot, error) {
	query := fmt.Sprintf("SELECT revision_id,BIN_TO_UUID(post_id) AS post_id,title,summary,cover_asset_id,published_at FROM %s WHERE revision_id=? LIMIT 1", m.table)
	var row PostRevisionCardSnapshot
	if err := m.conn.QueryRowCtx(ctx, &row, query, revisionID); err != nil {
		if err == sqlx.ErrNotFound {
			return nil, ErrNotFound
		}
		return nil, err
	}
	return &row, nil
}

func (m *customPostRevisionModel) FindOneByPostIdRevisionNumber(ctx context.Context, postID string, number uint64) (*PostRevision, error) {
	key, err := binaryUUID(postID)
	if err != nil {
		return nil, err
	}
	return m.decode(newPostRevisionModel(m.conn).FindOneByPostIdRevisionNumber(ctx, key, number))
}
