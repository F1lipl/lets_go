package model

import (
	"database/sql"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/zeromicro/go-zero/core/stores/sqlx"
)

func newInteractionTestDB(t *testing.T) *sql.DB {
	t.Helper()
	dsn := os.Getenv("INTEREST_MODEL_TEST_DSN")
	if dsn == "" {
		t.Skip("set INTEREST_MODEL_TEST_DSN to run against MySQL")
	}
	db, err := sql.Open("mysql", dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	// 让所有事务使用同一连接上的临时表。
	db.SetMaxOpenConns(1)
	for _, table := range []string{"user_content_interaction", "count_outbox"} {
		var name, ddl string
		if err := db.QueryRow("SHOW CREATE TABLE "+table).Scan(&name, &ddl); err != nil {
			t.Fatal(err)
		}
		if _, err := db.Exec(strings.Replace(ddl, "CREATE TABLE", "CREATE TEMPORARY TABLE", 1)); err != nil {
			t.Fatal(err)
		}
	}
	return db
}

func TestFavoriteMySQL(t *testing.T) {
	db := newInteractionTestDB(t)
	exec := func(query string, args ...any) {
		t.Helper()
		if _, err := db.Exec(query, args...); err != nil {
			t.Fatal(err)
		}
	}
	m := NewUserContentInteractionModel(sqlx.NewSqlConnFromDB(db))
	user, post := uuid.New(), uuid.New()
	favorite := func(wantChanged bool, version uint64) time.Time {
		t.Helper()
		changed, err := m.Favorite(t.Context(), user.String(), post.String())
		if err != nil || changed != wantChanged {
			t.Fatalf("changed=%v err=%v", changed, err)
		}
		row, err := m.FindOneByUserIdContentId(t.Context(), string(user[:]), string(post[:]))
		if err != nil || row.IsFavorited != 1 || row.FavoriteVersion != version || !row.FavoritedAt.Valid {
			t.Fatalf("row=%+v err=%v", row, err)
		}
		if version == 3 && (row.IsLiked != 1 || row.LikeVersion != 5 || !row.LikedAt.Valid) {
			t.Fatal("like state overwritten")
		}
		return row.FavoritedAt.Time
	}
	first := favorite(true, 1)
	if !favorite(false, 1).Equal(first) {
		t.Fatal("duplicate favorite changed the timestamp")
	}
	exec(`UPDATE user_content_interaction SET is_favorited=0, favorite_version=2,
		favorited_at='2020-01-01', is_liked=1, liked_at=NOW(6), like_version=5
		WHERE user_id=UUID_TO_BIN(?) AND content_id=UUID_TO_BIN(?)`, user.String(), post.String())
	if favorite(true, 3).Year() == 2020 {
		t.Fatal("favorite timestamp not refreshed")
	}
	var total, distinctIDs, valid int
	err := db.QueryRow(`SELECT COUNT(*), COUNT(DISTINCT payload->>'$.event_id'),
		SUM(payload->>'$.content_id' = ? AND payload->>'$.count_type' = 'favorite_count'
		    AND payload->'$.delta' = 1 AND published_at IS NULL) FROM count_outbox`,
		post.String()).Scan(&total, &distinctIDs, &valid)
	if err != nil || total != 2 || distinctIDs != 2 || valid != 2 {
		t.Fatalf("total=%d distinct=%d valid=%d err=%v", total, distinctIDs, valid, err)
	}

	// 模拟事件写入失败，确认收藏也回滚。
	exec("DROP TEMPORARY TABLE count_outbox")
	exec("CREATE TEMPORARY TABLE count_outbox (id INT)")
	if changed, err := m.CancelFavored(t.Context(), user.String(), post.String()); err == nil || changed {
		t.Fatalf("expected cancellation rollback, changed=%v err=%v", changed, err)
	}
	favorite(false, 3)
	if changed, err := m.Like(t.Context(), user.String(), uuid.NewString()); err == nil || changed {
		t.Fatalf("expected like rollback, changed=%v err=%v", changed, err)
	}
	changed, err := m.Favorite(t.Context(), user.String(), uuid.NewString())
	if err == nil || changed {
		t.Fatalf("expected rollback, changed=%v err=%v", changed, err)
	}
	if err := db.QueryRow("SELECT COUNT(*) FROM user_content_interaction").Scan(&total); err != nil || total != 1 {
		t.Fatalf("rows after rollback=%d err=%v", total, err)
	}
}
