package model

import "context"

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

	return m.applyInteraction(ctx, upsert, userID, contentID, "favorite_count", 1)
}
