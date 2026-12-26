package model

import "context"

func (m *customUserContentInteractionModel) CancelLike(ctx context.Context, userID, contentID string) (bool, error) {
	const query = `
		UPDATE user_content_interaction
		SET is_liked = 0, like_version = like_version + 1
		WHERE user_id = UUID_TO_BIN(?) AND content_id = UUID_TO_BIN(?)
		  AND is_liked = 1`

	return m.applyInteraction(ctx, query, userID, contentID, "likes_count", -1)
}
