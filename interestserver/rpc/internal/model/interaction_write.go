package model

import (
	"context"
	"encoding/json"
	"interestserver/relay/internal/event"

	"github.com/google/uuid"
	"github.com/zeromicro/go-zero/core/stores/sqlx"
)

// 关系变更与计数事件一起提交。重复操作不写事件。
func (m *customUserContentInteractionModel) applyInteraction(
	ctx context.Context, query, userID, contentID, countType string, delta int8,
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
		countEvent := event.CountEvent{
			EventID:   uuid.NewString(),
			ContentID: contentID,
			CountType: countType,
			Delta:     delta,
		}
		payload, err := json.Marshal(countEvent)
		if err != nil {
			return err
		}
		_, err = tx.ExecCtx(ctx, "INSERT INTO count_outbox (payload) VALUES (?)", payload)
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
