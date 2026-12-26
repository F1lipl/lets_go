package model

import (
	"context"

	"github.com/google/uuid"
	"github.com/zeromicro/go-zero/core/stores/sqlx"
)

// Favorite 接收规范格式的 UUID 文本。收藏状态和计数事件一起提交。
func (m *customUserContentInteractionModel) Favorite(ctx context.Context, userID, contentID string) (bool, error) {
	// 最后再写 is_favorited，前两个表达式需要读取原状态。
	const upsert = `
		INSERT INTO user_content_interaction
			(user_id, content_id, is_favorited, favorited_at, favorite_version)
		VALUES (UUID_TO_BIN(?), UUID_TO_BIN(?), 1, NOW(6), 1)
		ON DUPLICATE KEY UPDATE
			favorite_version = IF(is_favorited = 0, favorite_version + 1, favorite_version),
			favorited_at = IF(is_favorited = 0, NOW(6), favorited_at),
			is_favorited = 1`

	var changed bool
	err := m.conn.TransactCtx(ctx, func(ctx context.Context, tx sqlx.Session) error {
		result, err := tx.ExecCtx(ctx, upsert, userID, contentID)
		if err != nil {
			return err
		}
		// MySQL 默认 clientFoundRows=false，重复收藏返回 0。
		rows, err := result.RowsAffected()
		if err != nil || rows == 0 {
			return err
		}
		_, err = tx.ExecCtx(ctx, `
			INSERT INTO count_outbox (payload)
			VALUES (JSON_OBJECT('event_id', ?, 'content_id', ?, 'count_type', 'favorite_count', 'delta', 1))`,
			uuid.NewString(), contentID)
		if err != nil {
			return err
		}
		changed = true
		return nil
	})
	return changed && err == nil, err
}
