package logic

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"contentserver/internal/documentstore"
	"contentserver/internal/domain"
	"contentserver/internal/model"
	"contentserver/internal/svc"
	"contentserver/internal/types"

	"github.com/google/uuid"
	"github.com/zeromicro/go-zero/core/stores/sqlx"
)

type failDraftRefSession struct{ sqlx.Session }

func (s failDraftRefSession) ExecCtx(ctx context.Context, query string, args ...any) (sql.Result, error) {
	if strings.Contains(strings.ToLower(query), "insert into `content_asset_ref`") {
		return nil, errors.New("test reference write failure")
	}
	return s.Session.ExecCtx(ctx, query, args...)
}

type failDraftRefConn struct{ sqlx.SqlConn }

func (c failDraftRefConn) TransactCtx(ctx context.Context, fn func(context.Context, sqlx.Session) error) error {
	return c.SqlConn.TransactCtx(ctx, func(ctx context.Context, session sqlx.Session) error {
		return fn(ctx, failDraftRefSession{session})
	})
}

func TestCreateAndSavePostDraftMySQL(t *testing.T) {
	dsn := os.Getenv("CONTENT_MODEL_TEST_DSN")
	if dsn == "" {
		t.Skip("set CONTENT_MODEL_TEST_DSN for MySQL integration")
	}
	conn := sqlx.NewMysql(dsn)
	// sqlx caches MySQL connections for this DSN; other integration cases in
	// this package reuse it, so a single case must not close the shared pool.
	if _, err := conn.RawDB(); err != nil {
		t.Fatal(err)
	}
	store, err := documentstore.NewDirectory(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	authorID, coverID, imageID := uuid.NewString(), uuid.NewString(), uuid.NewString()
	draftID := ""
	t.Cleanup(func() {
		cleanupCtx, done := context.WithTimeout(context.Background(), 10*time.Second)
		defer done()
		if draftID != "" {
			for _, query := range []string{
				"DELETE FROM content_asset_ref WHERE owner_type=1 AND owner_id=?",
				"DELETE FROM post_draft WHERE draft_id=UUID_TO_BIN(?)",
			} {
				if _, err := conn.ExecCtx(cleanupCtx, query, draftID); err != nil {
					t.Errorf("fixture cleanup: %v", err)
				}
			}
		}
		for _, id := range []string{coverID, imageID} {
			if _, err := conn.ExecCtx(cleanupCtx, "DELETE FROM media_asset WHERE asset_id=?", id); err != nil {
				t.Errorf("fixture cleanup media: %v", err)
			}
		}
	})
	for _, id := range []string{coverID, imageID} {
		if _, err := model.NewMediaAssetModel(conn).Insert(ctx, &model.MediaAsset{
			AssetId: id, OwnerId: authorID, StorageProvider: "test", BucketName: "test",
			ObjectKey: id, MimeType: "image/jpeg", FileSize: 1, Status: 3,
		}); err != nil {
			t.Fatal(err)
		}
	}
	requestCtx := context.WithValue(context.WithValue(ctx, "userId", authorID), "sessionId", "test")
	createReq := &types.CreateDraftRequest{
		Visibility: "public", Title: "first", Cover: types.CoverInput{AssetId: coverID},
		Document: types.PostDocument{SchemaVersion: 1, Blocks: []types.ContentBlock{
			{BlockId: "image-1", BlockType: "image", AssetIds: []string{imageID}},
		}}, TagNames: []string{"#旅行"},
	}
	var before int
	if err := conn.QueryRowCtx(ctx, &before, "SELECT COUNT(*) FROM post_draft WHERE author_id=UUID_TO_BIN(?)", authorID); err != nil {
		t.Fatal(err)
	}
	if result, err := NewCreateDraftLogic(requestCtx, &svc.ServiceContext{DB: failDraftRefConn{conn}, Documents: store}).CreateDraft(createReq); err == nil || result != nil {
		t.Fatalf("failed reference write returned result=%+v err=%v", result, err)
	}
	var after int
	if err := conn.QueryRowCtx(ctx, &after, "SELECT COUNT(*) FROM post_draft WHERE author_id=UUID_TO_BIN(?)", authorID); err != nil || after != before {
		t.Fatalf("failed create left a draft: before=%d after=%d err=%v", before, after, err)
	}
	created, err := NewCreateDraftLogic(requestCtx, &svc.ServiceContext{DB: conn, Documents: store}).CreateDraft(createReq)
	if err != nil {
		t.Fatal(err)
	}
	draftID = created.DraftId
	if err := conn.QueryRowCtx(ctx, &after, "SELECT COUNT(*) FROM post WHERE author_id=UUID_TO_BIN(?)", authorID); err != nil || after != 0 {
		t.Fatalf("unexpected post on draft creation: %d, %v", after, err)
	}
	if created.DraftVersion != 1 || created.Status != "draft" {
		t.Fatalf("created = %+v", created)
	}
	opened, err := NewGetPostDraftLogic(requestCtx, &svc.ServiceContext{DB: conn, Documents: store}).GetPostDraft(&types.GetPostDraftRequest{DraftId: draftID})
	if err != nil || opened.Title != "first" || opened.PostVersion != 0 || opened.PostId != "" || opened.DraftVersion != 1 ||
		!opened.HasCover || opened.Cover.AssetId != coverID || len(opened.TagNames) != 1 || opened.TagNames[0] != "旅行" {
		t.Fatalf("reopened new draft = %+v err=%v", opened, err)
	}
	var refs int
	if err := conn.QueryRowCtx(ctx, &refs, "SELECT COUNT(*) FROM content_asset_ref WHERE owner_type=1 AND owner_id=? AND source_version=1", draftID); err != nil || refs != 2 {
		t.Fatalf("initial refs=%d err=%v", refs, err)
	}
	newDocument := types.PostDocument{SchemaVersion: 1, Blocks: []types.ContentBlock{
		{BlockId: "text-1", BlockType: "paragraph", Text: "updated"},
	}}
	saveReq := &types.SavePostDraftRequest{DraftId: draftID, ExpectedDraftVersion: 1, Title: "second", Visibility: "private", Document: newDocument}
	otherCtx := context.WithValue(context.WithValue(ctx, "userId", uuid.NewString()), "sessionId", "test")
	if _, err := NewGetPostDraftLogic(otherCtx, &svc.ServiceContext{DB: conn, Documents: store}).GetPostDraft(&types.GetPostDraftRequest{DraftId: draftID}); !errors.Is(err, domain.ErrPostOperationNotAllowed) {
		t.Fatalf("other author read: %v", err)
	}
	if _, err := NewGetPostDraftLogic(requestCtx, &svc.ServiceContext{DB: conn, Documents: store}).GetPostDraft(&types.GetPostDraftRequest{DraftId: uuid.NewString()}); !errors.Is(err, domain.ErrDraftNotFound) {
		t.Fatalf("missing post read: %v", err)
	}
	if _, err := NewSavePostDraftLogic(otherCtx, &svc.ServiceContext{DB: conn, Documents: store}).SavePostDraft(saveReq); !errors.Is(err, domain.ErrPostOperationNotAllowed) {
		t.Fatalf("other author save: %v", err)
	}
	unknownAssetReq := *saveReq
	unknownAssetReq.Cover = types.CoverInput{AssetId: uuid.NewString()}
	if _, err := NewSavePostDraftLogic(requestCtx, &svc.ServiceContext{DB: conn, Documents: store}).SavePostDraft(&unknownAssetReq); !errors.Is(err, domain.ErrMediaAssetNotFound) {
		t.Fatalf("unknown image: %v", err)
	}
	failSaveReq := *saveReq
	failSaveReq.Cover = types.CoverInput{AssetId: coverID}
	if result, err := NewSavePostDraftLogic(requestCtx, &svc.ServiceContext{DB: failDraftRefConn{conn}, Documents: store}).SavePostDraft(&failSaveReq); err == nil || result != nil {
		t.Fatalf("failed ref update returned result=%+v err=%v", result, err)
	}
	unchanged, err := model.NewPostDraftModel(conn).FindOne(ctx, draftID)
	if err != nil || unchanged.DraftVersion != 1 || unchanged.Title != "first" {
		t.Fatalf("failed save changed draft: %+v err=%v", unchanged, err)
	}
	saved, err := NewSavePostDraftLogic(requestCtx, &svc.ServiceContext{DB: conn, Documents: store}).SavePostDraft(saveReq)
	if err != nil || saved.DraftVersion != 2 || saved.DraftId != draftID || saved.UpdatedAt == "" {
		t.Fatalf("saved = %+v err=%v", saved, err)
	}
	row, err := model.NewPostDraftModel(conn).FindOne(ctx, draftID)
	if err != nil || row.DraftVersion != 2 || !domain.ValidDocumentID(row.DocumentId) || row.CoverAssetId.Valid || row.ImageCount != 0 {
		t.Fatalf("stored draft = %+v err=%v", row, err)
	}
	opened, err = NewGetPostDraftLogic(requestCtx, &svc.ServiceContext{DB: conn, Documents: store}).GetPostDraft(&types.GetPostDraftRequest{DraftId: draftID})
	if err != nil || opened.Visibility != "private" || opened.Title != "second" || opened.PostVersion != 0 || opened.PostId != "" || opened.DraftVersion != 2 || opened.HasCover || len(opened.TagNames) != 0 {
		t.Fatalf("reopened saved draft = %+v err=%v", opened, err)
	}
	raw, ok := opened.Document.(json.RawMessage)
	if !ok || domain.DocumentIDFor(string(raw)) != row.DocumentId {
		t.Fatal("draft read decoded or changed stored document JSON")
	}
	if err := conn.QueryRowCtx(ctx, &refs, "SELECT COUNT(*) FROM content_asset_ref WHERE owner_type=1 AND owner_id=?", draftID); err != nil || refs != 0 {
		t.Fatalf("replacement refs=%d err=%v", refs, err)
	}
	if _, err := NewSavePostDraftLogic(requestCtx, &svc.ServiceContext{DB: conn, Documents: store}).SavePostDraft(saveReq); !errors.Is(err, domain.ErrDraftVersionConflict) {
		t.Fatalf("stale save: %v", err)
	}
	concurrent := *saveReq
	concurrent.ExpectedDraftVersion = 2
	var wg sync.WaitGroup
	results := make(chan error, 2)
	for i := 0; i < 2; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, err := NewSavePostDraftLogic(requestCtx, &svc.ServiceContext{DB: conn, Documents: store}).SavePostDraft(&concurrent)
			results <- err
		}()
	}
	wg.Wait()
	close(results)
	successes, conflicts := 0, 0
	for err := range results {
		switch {
		case err == nil:
			successes++
		case errors.Is(err, domain.ErrDraftVersionConflict):
			conflicts++
		default:
			t.Fatalf("concurrent save: %v (%v)", err, errors.Unwrap(err))
		}
	}
	if successes != 1 || conflicts != 1 {
		t.Fatalf("concurrent saves: success=%d conflict=%d", successes, conflicts)
	}
	if _, err := NewDiscardDraftLogic(requestCtx, &svc.ServiceContext{DB: conn, Documents: store}).DiscardDraft(&types.DiscardDraftRequest{DraftId: draftID, ExpectedDraftVersion: 3}); err != nil {
		t.Fatal(err)
	}
	if _, err := NewGetPostDraftLogic(requestCtx, &svc.ServiceContext{DB: conn, Documents: store}).GetPostDraft(&types.GetPostDraftRequest{DraftId: draftID}); !errors.Is(err, domain.ErrDraftNotFound) {
		t.Fatalf("deleted draft read: %v", err)
	}
}
