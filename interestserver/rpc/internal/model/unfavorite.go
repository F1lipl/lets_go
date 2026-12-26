package model

import "context"

func (m *customUserContentInteractionModel) CancelFavored(ctx context.Context, userID, contentID string) (bool, error) {
	const query = `
		UPDATE user_content_interaction
		SET is_favorited = 0, favorite_version = favorite_version + 1
		WHERE user_id = UUID_TO_BIN(?) AND content_id = UUID_TO_BIN(?)
		  AND is_favorited = 1`

	return m.applyInteraction(ctx, query, userID, contentID, "favorite_count", -1)
}
