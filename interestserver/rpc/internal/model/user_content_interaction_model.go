package model

import (
	"context"
	"fmt"
	"time"

	"github.com/zeromicro/go-zero/core/stores/sqlx"
)

var _ UserContentInteractionModel = (*customUserContentInteractionModel)(nil)

type (
	// UserContentInteractionModel is an interface to be customized, add more methods here,
	// and implement the added methods in customUserContentInteractionModel.
	UserContentInteractionModel interface {
		userContentInteractionModel
		withSession(session sqlx.Session) UserContentInteractionModel
		Favorite(ctx context.Context, userID, contentID string) (bool, error)
		CancelFavored(ctx context.Context, userID, contentID string) (bool, error)
		Like(ctx context.Context, userID, contentID string) (bool, error)
		CancelLike(ctx context.Context, userID, contentID string) (bool, error)
		FindInteractionStatuses(ctx context.Context, userID string, contentIDs []string) ([]InteractionStatusRow, error)
		FindFavoriteListByUserID(ctx context.Context, userId string, cursor uint64, size uint32) ([]InteractionItem, error)
		FindLikedListByUserID(ctx context.Context, userId string, cursor uint64, size uint32) ([]InteractionItem, error)
	}

	customUserContentInteractionModel struct {
		*defaultUserContentInteractionModel
	}
)

// NewUserContentInteractionModel returns a model for the database table.
func NewUserContentInteractionModel(conn sqlx.SqlConn) UserContentInteractionModel {
	return &customUserContentInteractionModel{
		defaultUserContentInteractionModel: newUserContentInteractionModel(conn),
	}
}

func (m *customUserContentInteractionModel) withSession(session sqlx.Session) UserContentInteractionModel {
	return NewUserContentInteractionModel(sqlx.NewSqlConnFromSession(session))
}

type InteractionItem struct {
	ContentId string    `db:"content_id"`
	CreatedAt time.Time `db:"created_at"`
}

func (m *customUserContentInteractionModel) FindFavoriteListByUserID(
	ctx context.Context, userID string, cursor uint64, size uint32,
) ([]InteractionItem, error) {
	return m.findInteractionList(ctx, userID, cursor, size, "is_favorited", "favorited_at")
}

func (m *customUserContentInteractionModel) FindLikedListByUserID(
	ctx context.Context, userID string, cursor uint64, size uint32,
) ([]InteractionItem, error) {
	return m.findInteractionList(ctx, userID, cursor, size, "is_liked", "liked_at")
}

// Column names come only from the two fixed pairs above.
func (m *customUserContentInteractionModel) findInteractionList(
	ctx context.Context, userID string, cursor uint64, limit uint32, activeColumn, timeColumn string,
) ([]InteractionItem, error) {
	query := fmt.Sprintf(`
        SELECT BIN_TO_UUID(content_id) AS content_id, %s AS created_at
        FROM %s
        WHERE user_id = UUID_TO_BIN(?) AND %s = 1`, timeColumn, m.table, activeColumn)
	args := []any{userID}
	if cursor > 0 {
		query += " AND " + timeColumn + " < ?"
		args = append(args, time.UnixMicro(int64(cursor)))
	}
	query += " ORDER BY " + timeColumn + " DESC, id DESC LIMIT ?"
	args = append(args, limit)

	var rows []InteractionItem
	if err := m.conn.QueryRowsCtx(ctx, &rows, query, args...); err != nil {
		return nil, err
	}
	return rows, nil
}
