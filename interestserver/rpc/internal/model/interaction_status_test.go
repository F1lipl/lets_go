package model

import (
	"testing"

	"github.com/google/uuid"
	"github.com/zeromicro/go-zero/core/stores/sqlx"
)

func TestFindInteractionStatusesMySQL(t *testing.T) {
	db := newInteractionTestDB(t)
	m := NewUserContentInteractionModel(sqlx.NewSqlConnFromDB(db))
	user, other := uuid.NewString(), uuid.NewString()
	first, second, third := uuid.NewString(), uuid.NewString(), uuid.NewString()
	ctx := t.Context()
	if _, err := m.Like(ctx, user, first); err != nil {
		t.Fatal(err)
	}
	if _, err := m.Favorite(ctx, user, second); err != nil {
		t.Fatal(err)
	}
	if _, err := m.Like(ctx, other, third); err != nil {
		t.Fatal(err)
	}
	rows, err := m.FindInteractionStatuses(ctx, user, []string{third, second, first})
	if err != nil || len(rows) != 2 {
		t.Fatalf("rows=%v err=%v", rows, err)
	}
	states := make(map[string]uint64)
	for _, r := range rows {
		states[r.ContentID] = r.IsLiked | r.IsFavorited<<1
	}
	if states[first] != 1 || states[second] != 2 {
		t.Fatal(states)
	}
	rows, err = m.FindInteractionStatuses(ctx, user, []string{third})
	if err != nil || len(rows) != 0 {
		t.Fatalf("rows=%v err=%v", rows, err)
	}
}
