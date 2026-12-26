package model

import "context"

func (m *customUserContentInteractionModel) Like(ctx context.Context, userID, contentID string) (bool, error) {
	const upsert = `
		INSERT INTO user_content_interaction
			(user_id, content_id, is_liked, liked_at, like_version)
		VALUES (UUID_TO_BIN(?), UUID_TO_BIN(?), 1, NOW(6), 1)
		ON DUPLICATE KEY UPDATE
			like_version = IF(is_liked = 0, like_version + 1, like_version),
			liked_at = IF(is_liked = 0, NOW(6), liked_at),
			is_liked = 1`

	return m.applyInteraction(ctx, upsert, userID, contentID, "likes_count", 1)
}
