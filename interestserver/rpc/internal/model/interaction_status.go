package model

import (
	"context"
	"strings"
)

type InteractionStatusRow struct {
	ContentID   string `db:"content_id"`
	IsLiked     uint64 `db:"is_liked"`
	IsFavorited uint64 `db:"is_favorited"`
}

// FindInteractionStatuses 接收 UUID 文本。只转换查询参数，保留 (user_id, content_id) 索引可用性。
func (m *customUserContentInteractionModel) FindInteractionStatuses(ctx context.Context, userID string, contentIDs []string) ([]InteractionStatusRow, error) {
	if len(contentIDs) == 0 {
		return nil, nil
	}
	query := `SELECT BIN_TO_UUID(content_id) AS content_id, is_liked, is_favorited
        FROM ` + m.table + `
        WHERE user_id = UUID_TO_BIN(?) AND content_id IN (UUID_TO_BIN(?)` +
		strings.Repeat(",UUID_TO_BIN(?)", len(contentIDs)-1) + ")"
	args := make([]any, 1, len(contentIDs)+1)
	args[0] = userID
	for _, id := range contentIDs {
		args = append(args, id)
	}
	var rows []InteractionStatusRow
	if err := m.conn.QueryRowsCtx(ctx, &rows, query, args...); err != nil {
		return nil, err
	}
	return rows, nil
}
