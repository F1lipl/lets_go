package model

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"github.com/zeromicro/go-zero/core/stores/sqlx"
)

func TestUnfavoriteMySQL(t *testing.T) {
	db := newInteractionTestDB(t)
	m := NewUserContentInteractionModel(sqlx.NewSqlConnFromDB(db))
	user, post := uuid.New(), uuid.New()
	check := func(write func(context.Context, string, string) (bool, error), want bool) {
		t.Helper()
		changed, err := write(t.Context(), user.String(), post.String())
		if err != nil || changed != want {
			t.Fatalf("changed=%v want=%v err=%v", changed, want, err)
		}
	}
	read := func() *UserContentInteraction {
		t.Helper()
		row, err := m.FindOneByUserIdContentId(t.Context(), string(user[:]), string(post[:]))
		if err != nil {
			t.Fatal(err)
		}
		return row
	}

	check(m.CancelFavored, false)
	check(m.Favorite, true)
	check(m.Like, true)
	before := read()
	check(m.Like, false)
	check(m.CancelFavored, true)
	check(m.CancelFavored, false)
	after := read()
	if after.IsFavorited != 0 || after.FavoriteVersion != 2 || !after.FavoritedAt.Valid ||
		!after.FavoritedAt.Time.Equal(before.FavoritedAt.Time) {
		t.Fatalf("unexpected favorite state: %+v", after)
	}
	if after.IsLiked != 1 || after.LikeVersion != 1 || !after.LikedAt.Valid ||
		!after.LikedAt.Time.Equal(before.LikedAt.Time) {
		t.Fatalf("unexpected like state: %+v", after)
	}
	check(m.CancelLike, true)
	check(m.CancelLike, false)
	if row := read(); row.IsLiked != 0 || row.LikeVersion != 2 || row.FavoriteVersion != 2 {
		t.Fatalf("unexpected state after unlike: %+v", row)
	}

	var events string
	var total, distinctIDs int
	err := db.QueryRow(`SELECT COUNT(*), COUNT(DISTINCT payload->>'$.event_id'),
		GROUP_CONCAT(IF(payload->>'$.content_id' = ? AND JSON_TYPE(payload->'$.delta') = 'INTEGER',
			CONCAT(payload->>'$.count_type', ':', payload->>'$.delta'), NULL) ORDER BY id)
		FROM count_outbox`, post.String()).Scan(&total, &distinctIDs, &events)
	if err != nil || total != 4 || distinctIDs != 4 || events != "favorite_count:1,likes_count:1,favorite_count:-1,likes_count:-1" {
		t.Fatalf("total=%d distinct=%d events=%q err=%v", total, distinctIDs, events, err)
	}
}
