package model

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"testing"
	"time"

	"contentserver/internal/domain"

	"github.com/google/uuid"
	"github.com/zeromicro/go-zero/core/stores/sqlx"
)

// TestContentModelsAgainstMySQL exercises generated SQL against the migrated
// schema. All fixture writes use one transaction that is always rolled back.
func TestContentModelsAgainstMySQL(t *testing.T) {
	dsn := os.Getenv("CONTENT_MODEL_TEST_DSN")
	if dsn == "" {
		t.Skip("set CONTENT_MODEL_TEST_DSN to run the MySQL integration test")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	conn := sqlx.NewMysql(dsn)
	db, err := conn.RawDB()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	var obsolete int
	err = conn.QueryRowCtx(ctx, &obsolete, "SELECT COUNT(*) FROM information_schema.COLUMNS WHERE TABLE_SCHEMA=DATABASE() AND (COLUMN_NAME LIKE 'route\\_%' OR COLUMN_NAME='presentation_mode' OR COLUMN_NAME IN ('create_request_id','publish_request_id','upload_request_id','document_schema_version','document_json','plain_text') OR TABLE_NAME='post_revision_place')")
	if err != nil || obsolete != 0 {
		t.Fatalf("obsolete schema fields = %d, error = %v", obsolete, err)
	}

	var documentIndexes int
	err = conn.QueryRowCtx(ctx, &documentIndexes, `SELECT COUNT(DISTINCT TABLE_NAME)
        FROM information_schema.STATISTICS
        WHERE TABLE_SCHEMA=DATABASE() AND TABLE_NAME IN ('post_draft','post_revision')
          AND COLUMN_NAME='document_id' AND SEQ_IN_INDEX=1 AND NON_UNIQUE=1
          AND SUB_PART IS NULL AND IS_VISIBLE='YES'`)
	if err != nil || documentIndexes != 2 {
		t.Fatalf("tables with document reference indexes = %d, want 2, error = %v", documentIndexes, err)
	}

	var binaryColumns int
	err = conn.QueryRowCtx(ctx, &binaryColumns, `SELECT COUNT(*) FROM information_schema.COLUMNS
        WHERE TABLE_SCHEMA=DATABASE() AND COLUMN_TYPE='binary(16)' AND IS_NULLABLE='NO'
          AND ((COLUMN_NAME='post_id' AND TABLE_NAME IN ('post','post_revision','post_card_projection','post_stats'))
            OR (COLUMN_NAME='author_id' AND TABLE_NAME IN ('post','post_draft','post_card_projection')) OR (COLUMN_NAME='draft_id' AND TABLE_NAME='post_draft'))`)
	if err != nil || binaryColumns != 8 {
		t.Fatalf("binary UUID columns = %d, want 8, error = %v", binaryColumns, err)
	}

	// Include zero and non-UTF-8 bytes and exercise the UUIDv7 byte order.
	id, err := uuid.NewV7()
	if err != nil {
		t.Fatal(err)
	}
	id[12], id[13] = 0, 0xff
	postID, revisionID, authorID := id.String(), uuid.NewString(), uuid.NewString()
	rollback := errors.New("rollback integration fixtures")
	err = conn.TransactCtx(ctx, func(ctx context.Context, session sqlx.Session) error {
		tx := sqlx.NewSqlConnFromSession(session)
		_, err := NewPostModel(tx).Insert(ctx, &Post{
			PostId: postID, AuthorId: authorID,
			LifecycleStatus: 3, Visibility: 3, AvailabilityStatus: 1, PostVersion: 1,
		})
		if err != nil {
			return fmt.Errorf("insert post: %w", err)
		}
		var matched int
		if err := tx.QueryRowCtx(ctx, &matched, "SELECT COUNT(*) FROM post WHERE post_id=UUID_TO_BIN(?,0) AND author_id=UUID_TO_BIN(?,0)", postID, authorID); err != nil || matched != 1 {
			return fmt.Errorf("unexpected stored UUID bytes: matches=%d, error=%v", matched, err)
		}
		post, err := NewPostModel(tx).FindOne(ctx, postID)
		if err != nil || post.PostId != postID || post.AuthorId != authorID {
			return fmt.Errorf("post IDs did not round-trip: %v", err)
		}
		stats := NewPostStatsModel(tx)
		if _, err := stats.Insert(ctx, &PostStats{PostId: postID, LikeCount: 1}); err != nil {
			return err
		}
		counts, err := stats.FindByIDs(ctx, []string{postID, uuid.NewString()})
		if err != nil || len(counts) != 1 || counts[0].PostId != postID || counts[0].LikeCount != 1 {
			return fmt.Errorf("stats did not round-trip: %v", err)
		}
		if err := stats.Delete(ctx, postID); err != nil {
			return err
		}
		drafts := NewPostDraftModel(tx)
		draft := &PostDraft{
			DraftId: postID, AuthorId: authorID, Visibility: 3, DraftVersion: 1,
			Title: "A text and image post", Summary: "summary",
			DocumentId:   domain.DocumentIDFor(`{"schemaVersion":1,"blocks":[]}`),
			TagNamesJson: "[]",
		}
		if _, err := drafts.Insert(ctx, draft); err != nil {
			return fmt.Errorf("insert draft: %w", err)
		}
		draft.Title = "Updated title"
		if err := drafts.UpdateWithVersion(ctx, draft, 1); err != nil {
			return fmt.Errorf("update draft: %w", err)
		}
		if err := drafts.UpdateWithVersion(ctx, draft, 1); !errors.Is(err, ErrVersionConflict) {
			return fmt.Errorf("stale draft update error = %v, want %v", err, ErrVersionConflict)
		}
		gotDraft, err := drafts.FindOne(ctx, postID)
		if err != nil {
			return fmt.Errorf("read draft: %w", err)
		}
		if gotDraft.DraftId != postID || gotDraft.PostId.Valid || gotDraft.AuthorId != authorID || gotDraft.Title != draft.Title || gotDraft.DraftVersion != 2 || gotDraft.DocumentId != draft.DocumentId {
			return errors.New("draft did not round-trip")
		}
		revisions := NewPostRevisionModel(tx)
		now := time.Now().UTC().Truncate(time.Millisecond)
		revision := &PostRevision{
			RevisionId: revisionID, PostId: postID, RevisionNumber: 1,
			SourceDraftVersion: 2,
			Title:              draft.Title, Summary: draft.Summary, DocumentId: draft.DocumentId,
			BlockCount: 1, PublishedAt: now,
		}
		if _, err := revisions.Insert(ctx, revision); err != nil {
			return fmt.Errorf("insert revision: %w", err)
		}
		gotRevision, err := revisions.FindOneByPostIdRevisionNumber(ctx, postID, revision.RevisionNumber)
		if err != nil {
			return fmt.Errorf("read revision: %w", err)
		}
		if gotRevision.PostId != postID || gotRevision.RevisionId != revisionID || gotRevision.Title != draft.Title {
			return errors.New("revision did not round-trip")
		}
		cards := NewPostCardProjectionModel(tx)
		card := &PostCardProjection{
			PostId: postID, RevisionId: revisionID, AuthorId: authorID,
			Title: revision.Title, Summary: revision.Summary, Visibility: 1,
			AvailabilityStatus: 1, PublishedAt: now, SourcePostVersion: 2,
		}
		if _, err := cards.Insert(ctx, card); err != nil {
			return fmt.Errorf("insert card: %w", err)
		}
		card.Visibility, card.SourcePostVersion = 3, 3
		if err := cards.Update(ctx, card); err != nil {
			return fmt.Errorf("update card: %w", err)
		}
		gotCard, err := cards.FindOne(ctx, postID)
		if err != nil {
			return fmt.Errorf("read card: %w", err)
		}
		if gotCard.PostId != postID || gotCard.AuthorId != authorID || gotCard.Visibility != 3 || gotCard.RevisionId != revisionID || gotCard.SourcePostVersion != 3 {
			return errors.New("card did not round-trip")
		}
		if gotCard.CoverAssetId != (sql.NullString{}) {
			return errors.New("nullable cover did not round-trip")
		}
		return rollback
	})
	if !errors.Is(err, rollback) {
		t.Fatalf("model round-trip failed: %v", err)
	}
	if _, err := NewPostModel(conn).FindOne(ctx, postID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("fixtures were not rolled back: %v", err)
	}
}
