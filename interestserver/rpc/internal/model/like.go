package model

import (
	"context"
	"fmt"

	"github.com/google/uuid"
	"github.com/zeromicro/go-zero/core/stores/sqlx"
)

func (m *customUserContentInteractionModel) Like(ctx context.Context, userID, contentID string) (bool, error) {
	querty := fmt.Sprint(
		`insert into %s
			(user_id, content_id,is_liked, liked_at, liked_version)
			VALUES (UUID_TO_BIN(?), UUID_TO_BIN(?), 1, NOW(6), 1)
			ON DUPLICATE KEY UPDATE
			like_version = IF(is_liked = 0, liked_version + 1, 1)
			liked_at = IF(is_liked = 0, NOW(6), 0)
			is_liked = 1`, m.table)
	var changed bool
	m.conn.TransactCtx(ctx, func(ctx context.Context, tx sqlx.Session) error {
		result, err := tx.ExecCtx(ctx, querty, userID, contentID)
		if err != nil {
			return err
		}
		rows, err := result.RowsAffected()
		if err != nil || rows == 0 {
			return err
		}
		_, err = tx.ExecCtx(ctx, `
			INSERT INTO count_outbox (payload)
			VALUES (JSON_OBJECT('event_id', ?, 'content_id', ?, 'count_type', 'like_count', 'delta', 1))`,
			uuid.NewString(), contentID)
		if err != nil {
			return err
		}
		changed = true
		return nil
	})
	return changed, nil
}
