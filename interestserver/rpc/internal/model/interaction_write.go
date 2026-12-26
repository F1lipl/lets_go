package model

import (
	"context"

	"github.com/google/uuid"
	"github.com/zeromicro/go-zero/core/stores/sqlx"
)

// 关系变更与计数事件一起提交。重复操作不写事件。
func (m *customUserContentInteractionModel) applyInteraction(
	ctx context.Context, query, userID, contentID, countType string, delta int64,
) (bool, error) {
	var changed bool
	err := m.conn.TransactCtx(ctx, func(ctx context.Context, tx sqlx.Session) error {
		result, err := tx.ExecCtx(ctx, query, userID, contentID)
		if err != nil {
			return err
		}
		// MySQL 默认 clientFoundRows=false，重复操作返回 0。
		rows, err := result.RowsAffected()
		if err != nil || rows == 0 {
			return err
		}
		_, err = tx.ExecCtx(ctx, `
			INSERT INTO count_outbox (payload)
			VALUES (JSON_OBJECT('event_id', ?, 'content_id', ?, 'count_type', ?, 'delta', CAST(? AS SIGNED)))`,
			uuid.NewString(), contentID, countType, delta)
		if err != nil {
			return err
		}
		changed = true
		return nil
	})
	if err != nil {
		return false, err
	}
	return changed, nil
}
