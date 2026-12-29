package logic

import (
	"context"
	"database/sql"
	"errors"
	"os"
	"strings"
	"sync"
	"sync/atomic"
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

// Fail after revision and post writes to verify that the whole transaction rolls back.
type failOutboxSession struct{ sqlx.Session }

func (s failOutboxSession) ExecCtx(ctx context.Context, query string, args ...any) (sql.Result, error) {
	if strings.Contains(query, "INSERT INTO outbox_event") {
		return nil, errors.New("test outbox failure")
	}
	return s.Session.ExecCtx(ctx, query, args...)
}

type failOutboxConn struct{ sqlx.SqlConn }

type countingOutboxNotifier struct{ count atomic.Int64 }

func (n *countingOutboxNotifier) NotifyOutboxCommitted() { n.count.Add(1) }

func (c failOutboxConn) TransactCtx(ctx context.Context, fn func(context.Context, sqlx.Session) error) error {
	return c.SqlConn.TransactCtx(ctx, func(ctx context.Context, session sqlx.Session) error {
		return fn(ctx, failOutboxSession{session})
	})
}

func TestPublishPostMySQL(t *testing.T) {
	dsn := os.Getenv("CONTENT_MODEL_TEST_DSN")
	if dsn == "" {
		t.Skip("set CONTENT_MODEL_TEST_DSN for MySQL integration")
	}
	conn := sqlx.NewMysql(dsn)
	// sqlx caches MySQL connections for this DSN across integration cases.
	if _, err := conn.RawDB(); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	postID := ""
	draftID, authorID, assetID := uuid.NewString(), uuid.NewString(), uuid.NewString()
	tagName := "travel-" + draftID[:8]
	// Only remove rows belonging to this test's generated IDs.
	t.Cleanup(func() {
		cleanupCtx, done := context.WithTimeout(context.Background(), 10*time.Second)
		defer done()
		queries := []struct {
			sql  string
			args []any
		}{
			{"DELETE FROM outbox_event WHERE aggregate_id=?", []any{postID}},
			{"DELETE FROM content_asset_ref WHERE asset_id=?", []any{assetID}},
			{"DELETE FROM post_revision_tag WHERE revision_id IN (SELECT revision_id FROM post_revision WHERE post_id=UUID_TO_BIN(?))", []any{postID}},
			{"DELETE FROM post_revision WHERE post_id=UUID_TO_BIN(?)", []any{postID}},
			{"DELETE FROM tag WHERE normalized_name=? AND created_by=?", []any{tagName, authorID}},
			{"DELETE FROM post_draft WHERE author_id=UUID_TO_BIN(?)", []any{authorID}},
			{"DELETE FROM post WHERE post_id=UUID_TO_BIN(?)", []any{postID}},
			{"DELETE FROM media_asset WHERE asset_id=?", []any{assetID}},
		}
		for _, q := range queries {
			if _, err := conn.ExecCtx(cleanupCtx, q.sql, q.args...); err != nil {
				t.Errorf("fixture cleanup: %v", err)
			}
		}
	})
	if _, err := model.NewMediaAssetModel(conn).Insert(ctx, &model.MediaAsset{
		AssetId: assetID, OwnerId: authorID, StorageProvider: "test", BucketName: "test",
		ObjectKey: assetID, MimeType: "image/jpeg", FileSize: 1, Status: 3,
	}); err != nil {
		t.Fatal(err)
	}
	document := `{"schemaVersion":1,"blocks":[{"BlockID":"b1","BlockType":"paragraph","Text":"hello"}]}`
	if _, err := model.NewPostDraftModel(conn).Insert(ctx, &model.PostDraft{
		DraftId: draftID, AuthorId: authorID, Visibility: 1, DraftVersion: 1, Title: "first", CoverAssetId: sql.NullString{String: assetID, Valid: true},
		DocumentId: domain.DocumentIDFor(document), TagNamesJson: `["` + tagName + `"]`, BlockCount: 1,
	}); err != nil {
		t.Fatal(err)
	}
	notifier := &countingOutboxNotifier{}
	call := func(c sqlx.SqlConn, actor string, version, draftVersion uint64) (*types.PublishPostData, error) {
		requestCtx := context.WithValue(context.WithValue(ctx, "userId", actor), "sessionId", "test")
		logic := NewPublishPostLogic(requestCtx, &svc.ServiceContext{DB: c, OutboxNotifier: notifier})
		return logic.PublishPost(&types.PublishPostRequest{DraftId: draftID, ExpectedPostVersion: version, ExpectedDraftVersion: draftVersion})
	}
	if _, err := call(conn, uuid.NewString(), 0, 1); !errors.Is(err, domain.ErrPostOperationNotAllowed) {
		t.Fatalf("different author: %v", err)
	}
	if _, err := call(conn, authorID, 0, 2); !errors.Is(err, domain.ErrDraftVersionConflict) {
		t.Fatalf("draft conflict: %v", err)
	}
	if _, err := conn.ExecCtx(ctx, "UPDATE media_asset SET status=2 WHERE asset_id=?", assetID); err != nil {
		t.Fatal(err)
	}
	if _, err := call(conn, authorID, 0, 1); !errors.Is(err, domain.ErrMediaAssetNotReady) {
		t.Fatalf("unfinished asset: %v", err)
	}
	if _, err := conn.ExecCtx(ctx, "UPDATE media_asset SET status=3 WHERE asset_id=?", assetID); err != nil {
		t.Fatal(err)
	}
	if _, err := conn.ExecCtx(ctx, "UPDATE post_draft SET image_count=1 WHERE draft_id=UUID_TO_BIN(?)", draftID); err != nil {
		t.Fatal(err)
	}
	if _, err := call(conn, authorID, 0, 1); !errors.Is(err, domain.ErrDraftContentInvalid) {
		t.Fatalf("missing image references: %v", err)
	}
	if _, err := conn.ExecCtx(ctx, "UPDATE post_draft SET image_count=0 WHERE draft_id=UUID_TO_BIN(?)", draftID); err != nil {
		t.Fatal(err)
	}
	if result, err := call(failOutboxConn{conn}, authorID, 0, 1); err == nil || result != nil {
		t.Fatal("failed outbox returned success")
	}
	if got := notifier.count.Load(); got != 0 {
		t.Fatalf("outbox notified before a successful commit: %d", got)
	}
	var count int
	if err := conn.QueryRowCtx(ctx, &count, "SELECT COUNT(*) FROM post_revision WHERE source_draft_id=UUID_TO_BIN(?)", draftID); err != nil || count != 0 {
		t.Fatalf("rollback revision count=%d err=%v", count, err)
	}
	if err := conn.QueryRowCtx(ctx, &count, "SELECT COUNT(*) FROM post WHERE author_id=UUID_TO_BIN(?)", authorID); err != nil || count != 0 {
		t.Fatalf("rollback post: %d %v", count, err)
	}
	first, err := call(conn, authorID, 0, 1)
	if err != nil {
		t.Fatal(err)
	}
	postID = first.PostId
	if first.RevisionNumber != 1 || first.PostVersion != 1 || first.PostId == draftID {
		t.Fatalf("first publication: %+v", first)
	}
	var firstTagCount int
	if err := conn.QueryRowCtx(ctx, &firstTagCount,
		"SELECT COUNT(*) FROM post_revision_tag WHERE revision_id=? AND tag_name_snapshot=?", first.RevisionId, tagName); err != nil || firstTagCount != 1 {
		t.Fatalf("first revision tags: count=%d err=%v", firstTagCount, err)
	}
	if got := notifier.count.Load(); got != 1 {
		t.Fatalf("first committed publication notifications: %d", got)
	}
	if _, err := model.NewPostDraftModel(conn).FindOne(ctx, draftID); !errors.Is(err, model.ErrNotFound) {
		t.Fatalf("draft left after publish: %v", err)
	}
	retry, err := call(conn, authorID, 0, 1)
	if err != nil || *retry != *first {
		t.Fatalf("publish replay: %+v %v", retry, err)
	}
	firstRow, _ := model.NewPostModel(conn).FindOne(ctx, postID)
	requestCtx := context.WithValue(context.WithValue(ctx, "userId", authorID), "sessionId", "test")
	store, err := documentstore.NewDirectory(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	service := &svc.ServiceContext{DB: conn, Documents: store}
	edit := func() string {
		t.Helper()
		data, err := NewEditPostLogic(requestCtx, service).EditPost(&types.EditPostRequest{PostId: postID, ExpectedPostVersion: 1})
		if err != nil {
			t.Fatal(err)
		}
		return data.DraftId
	}
	original := edit()
	if original != edit() {
		t.Fatal("edit did not resume")
	}
	if _, err := NewDiscardDraftLogic(requestCtx, service).DiscardDraft(&types.DiscardDraftRequest{DraftId: original, ExpectedDraftVersion: 1}); err != nil {
		t.Fatal(err)
	}
	if err := conn.QueryRowCtx(ctx, &count, "SELECT COUNT(*) FROM content_asset_ref WHERE owner_type=1 AND owner_id=?", original); err != nil || count != 0 {
		t.Fatalf("discard refs: %d %v", count, err)
	}
	draftID = edit()
	if draftID == original {
		t.Fatal("discarded draft ID reused")
	}
	editRow, err := model.NewPostDraftModel(conn).FindOne(ctx, draftID)
	if err != nil || editRow.Title != "first" || editRow.BaseRevisionId.String != first.RevisionId || editRow.DocumentId != domain.DocumentIDFor(document) || !strings.Contains(editRow.TagNamesJson, tagName) {
		t.Fatalf("edit: %+v %v", editRow, err)
	}
	saved, err := NewSavePostDraftLogic(requestCtx, service).SavePostDraft(&types.SavePostDraftRequest{
		DraftId: draftID, ExpectedDraftVersion: 1, Title: "second", Cover: types.CoverInput{AssetId: assetID},
		TagNames: []string{tagName}, Document: types.PostDocument{SchemaVersion: 1, Blocks: []types.ContentBlock{{BlockId: "image", BlockType: "image", AssetIds: []string{assetID}}}},
	})
	if err != nil || saved.DraftVersion != 2 {
		t.Fatalf("save edit: %+v %v", saved, err)
	}
	if _, err := NewDiscardDraftLogic(requestCtx, service).DiscardDraft(&types.DiscardDraftRequest{DraftId: draftID, ExpectedDraftVersion: 1}); !errors.Is(err, domain.ErrDraftVersionConflict) {
		t.Fatalf("stale discard: %v", err)
	}
	if _, err := call(conn, authorID, 0, 2); !errors.Is(err, domain.ErrPostVersionConflict) {
		t.Fatalf("stale publish: %v", err)
	}
	var wg sync.WaitGroup
	results := make(chan error, 2)
	for i := 0; i < 2; i++ {
		wg.Add(1)
		go func() { defer wg.Done(); _, err := call(conn, authorID, 1, 2); results <- err }()
	}
	wg.Wait()
	close(results)
	success, conflicts := 0, 0
	for err := range results {
		if err == nil {
			success++
		} else if errors.Is(err, domain.ErrPostVersionConflict) {
			conflicts++
		} else {
			t.Fatal(err)
		}
	}
	if success != 2 || conflicts != 0 {
		t.Fatalf("concurrent results: %d successes, %d conflicts", success, conflicts)
	}
	if got := notifier.count.Load(); got != 2 {
		t.Fatalf("committed publication notifications: %d", got)
	}
	row, err := model.NewPostModel(conn).FindOne(ctx, postID)
	if err != nil || row.RevisionSequence != 2 || row.PostVersion != 2 || row.LifecycleStatus != 3 || !row.FirstPublishedAt.Time.Equal(firstRow.FirstPublishedAt.Time) {
		t.Fatalf("republish post: %+v %v", row, err)
	}
	oldRevision, err := model.NewPostRevisionModel(conn).FindOne(ctx, first.RevisionId)
	if err != nil || oldRevision.Title != "first" {
		t.Fatalf("old snapshot changed: %+v %v", oldRevision, err)
	}
	if oldRevision.DocumentId != editRow.DocumentId {
		t.Fatal("publication changed document reference")
	}
	if err := conn.QueryRowCtx(ctx, &count, "SELECT COUNT(*) FROM outbox_event WHERE aggregate_id=? AND status=1 AND event_type='PostPublished'", postID); err != nil || count != 2 {
		t.Fatalf("outbox count=%d err=%v", count, err)
	}
	if err := conn.QueryRowCtx(ctx, &count, "SELECT COUNT(*) FROM content_asset_ref WHERE owner_type=2 AND owner_id=? AND usage_type=2", row.PublishedRevisionId.String); err != nil || count != 1 {
		t.Fatalf("published image references: %d %v", count, err)
	}
	next, err := NewEditPostLogic(requestCtx, service).EditPost(&types.EditPostRequest{PostId: postID, ExpectedPostVersion: 2})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := NewDeletePostLogic(requestCtx, service).DeletePost(&types.DeletePostRequest{PostId: postID, ExpectedPostVersion: 2}); err != nil {
		t.Fatal(err)
	}
	if _, err := model.NewPostDraftModel(conn).FindOne(ctx, next.DraftId); !errors.Is(err, model.ErrNotFound) {
		t.Fatalf("orphan edit after delete: %v", err)
	}
	if _, err := call(conn, authorID, 4, 2); !errors.Is(err, domain.ErrPostAlreadyDeleted) {
		t.Fatalf("deleted post: %v", err)
	}
	if got := notifier.count.Load(); got != 2 {
		t.Fatalf("failed publications triggered notifications: %d", got)
	}
}
