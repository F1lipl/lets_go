package logic

import (
	"context"
	"os"
	"strings"
	"testing"
	"time"

	"interestserver/rpc/internal/model"
	"interestserver/rpc/internal/svc"
	"interestserver/rpc/pb"

	"github.com/google/uuid"
	"github.com/zeromicro/go-zero/core/stores/sqlx"
)

type likedListReader struct {
	model.UserContentInteractionModel
}

func (likedListReader) FindLikedListByUserID(_ context.Context, _ string, _ uint64, limit uint32) ([]model.InteractionItem, error) {
	items := make([]model.InteractionItem, limit)
	for i := range items {
		items[i] = model.InteractionItem{ContentId: uuid.NewString(), CreatedAt: time.UnixMicro(1000 - int64(i))}
	}
	return items, nil
}

func TestLikedListDefaultPage(t *testing.T) {
	l := NewGetLikedContentListLogic(t.Context(), &svc.ServiceContext{InteractionModel: likedListReader{}})
	page, err := l.GetLikedContentList(&pb.GetInteractionListReq{UserId: uuid.NewString()})
	if err != nil || len(page.GetItems()) != 20 || !page.HasMore || page.NextCursor != 981 || page.Items[19].CreatedAt != 981 {
		t.Fatalf("page=%v err=%v", page, err)
	}
}

func TestLikedListMySQL(t *testing.T) {
	dsn := os.Getenv("INTEREST_MODEL_TEST_DSN")
	if dsn == "" {
		t.Skip("set INTEREST_MODEL_TEST_DSN to run against MySQL")
	}
	db, err := sqlx.NewMysql(dsn).RawDB()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	tx, err := db.BeginTx(t.Context(), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()

	// Keep all fixtures in a connection-local copy of the real table.
	var name, ddl string
	if err := tx.QueryRow("SHOW CREATE TABLE user_content_interaction").Scan(&name, &ddl); err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(strings.Replace(ddl, "CREATE TABLE", "CREATE TEMPORARY TABLE", 1)); err != nil {
		t.Fatal(err)
	}
	user := uuid.NewString()
	base := time.UnixMicro(1735000000123456)
	insert := func(userID string, liked bool, offset int) string {
		t.Helper()
		post := uuid.NewString()
		delta := time.Duration(offset) * time.Microsecond
		_, err := tx.Exec(`INSERT INTO user_content_interaction
			(user_id, content_id, is_liked, liked_at, like_version, is_favorited, favorited_at, favorite_version)
			VALUES (UUID_TO_BIN(?), UUID_TO_BIN(?), ?, ?, 1, 1, ?, 1)`,
			userID, post, liked, base.Add(delta), base.Add(-delta))
		if err != nil {
			t.Fatal(err)
		}
		return post
	}
	newest := insert(user, true, 1)
	oldest := insert(user, true, 0)
	insert(user, false, 2)
	insert(uuid.NewString(), true, 3)

	conn := sqlx.NewSqlConnFromSession(sqlx.NewSessionFromTx(tx))
	sc := &svc.ServiceContext{InteractionModel: model.NewUserContentInteractionModel(conn)}
	l := NewGetLikedContentListLogic(t.Context(), sc)
	req := &pb.GetInteractionListReq{UserId: user, PageSize: 1}
	page, err := l.GetLikedContentList(req)
	if err != nil || len(page.GetItems()) != 1 || page.Items[0].ContentId != newest ||
		!page.HasMore || page.NextCursor != uint64(base.UnixMicro()+1) {
		t.Fatalf("first page=%v err=%v", page, err)
	}
	req.Cursor = page.NextCursor
	page, err = l.GetLikedContentList(req)
	if err != nil || len(page.GetItems()) != 1 || page.Items[0].ContentId != oldest ||
		page.HasMore || page.NextCursor != 0 {
		t.Fatalf("last page=%v err=%v", page, err)
	}
	favorites, err := NewGetFavoriteContentListLogic(t.Context(), sc).GetFavoriteContentList(
		&pb.GetInteractionListReq{UserId: user})
	if err != nil || len(favorites.GetItems()) != 3 || favorites.Items[0].ContentId != oldest {
		t.Fatalf("favorites=%v err=%v", favorites, err)
	}
}
