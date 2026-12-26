package model

import (
	"context"
	"fmt"
)

func (m *customUserContentInteractionModel) CancelLike(ctx context.Context, userID, contentID string) (bool, error) {
	query := fmt.Sprint(
		`UPDATE %S
  		     SET is_like = 0,like_version=like_version+1
			 WHERE user_id=UUID_TO_BIN(?) AND content_id=UUID_TO_BIN(?) AND is_like=1
            `, m.table)
	return m.applyInteraction(ctx, query, userID, contentID, "like_count", -1)
}
