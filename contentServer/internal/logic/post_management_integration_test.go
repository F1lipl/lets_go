package logic

import (
	"context"
	"database/sql"
	"errors"
	"os"
	"sort"
	"strings"
	"sync"
	"testing"
	"time"

	"contentserver/internal/domain"
	"contentserver/internal/ecode"
	"contentserver/internal/model"
	"contentserver/internal/respository"
	"contentserver/internal/svc"
	"contentserver/internal/types"
	"github.com/google/uuid"
	"github.com/zeromicro/go-zero/core/stores/sqlx"
)

// Lists must work without loading any document, even for the creator's view.
type summaryOnlyConn struct {
	sqlx.SqlConn
	failStats bool
}

func (c summaryOnlyConn) QueryRowsCtx(ctx context.Context, dest any, query string, args ...any) error {
	if strings.Contains(query, "document_id") {
		return errors.New("list attempted to load document")
	}
	if c.failStats && strings.Contains(query, "`post_stats`") {
		return errors.New("test stats unavailable")
	}
	return c.SqlConn.QueryRowsCtx(ctx, dest, query, args...)
}

type failVisibilitySession struct{ sqlx.Session }

func (s failVisibilitySession) ExecCtx(ctx context.Context, query string, args ...any) (sql.Result, error) {
	if strings.Contains(query, "update `post_card_projection` set visibility") {
		return nil, errors.New("test visibility projection failure")
	}
	return s.Session.ExecCtx(ctx, query, args...)
}

type failVisibilityConn struct{ sqlx.SqlConn }

func (c failVisibilityConn) TransactCtx(ctx context.Context, fn func(context.Context, sqlx.Session) error) error {
	return c.SqlConn.TransactCtx(ctx, func(ctx context.Context, tx sqlx.Session) error { return fn(ctx, failVisibilitySession{tx}) })
}

func TestPostManagementMySQL(t *testing.T) {
	dsn := os.Getenv("CONTENT_MODEL_TEST_DSN")
	if dsn == "" {
		t.Skip("set CONTENT_MODEL_TEST_DSN for MySQL integration")
	}
	conn := sqlx.NewMysql(dsn)
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()
	authorID, assetID := uuid.NewString(), uuid.NewString()
	var postIDs, revisionIDs, tagIDs []string
	t.Cleanup(func() {
		cleanupCtx, done := context.WithTimeout(context.Background(), 10*time.Second)
		defer done()
		for _, id := range revisionIDs {
			for _, query := range []string{"DELETE FROM post_revision_tag WHERE revision_id=?", "DELETE FROM post_revision WHERE revision_id=?"} {
				if _, err := conn.ExecCtx(cleanupCtx, query, id); err != nil {
					t.Errorf("cleanup revision: %v", err)
				}
			}
		}
		for _, id := range postIDs {
			if _, err := conn.ExecCtx(cleanupCtx, "DELETE FROM post_draft WHERE draft_id=UUID_TO_BIN(?)", id); err != nil {
				t.Errorf("cleanup draft: %v", err)
			}
		}
		for _, id := range postIDs {
			for _, query := range []string{"DELETE FROM post_card_projection WHERE post_id=UUID_TO_BIN(?)", "DELETE FROM post_stats WHERE post_id=UUID_TO_BIN(?)", "DELETE FROM post WHERE post_id=UUID_TO_BIN(?)"} {
				if _, err := conn.ExecCtx(cleanupCtx, query, id); err != nil {
					t.Errorf("cleanup post: %v", err)
				}
			}
		}
		for _, id := range tagIDs {
			if _, err := conn.ExecCtx(cleanupCtx, "DELETE FROM tag WHERE tag_id=?", id); err != nil {
				t.Errorf("cleanup tag: %v", err)
			}
		}
		if _, err := conn.ExecCtx(cleanupCtx, "DELETE FROM media_asset WHERE asset_id=?", assetID); err != nil {
			t.Errorf("cleanup asset: %v", err)
		}
	})
	if _, err := model.NewMediaAssetModel(conn).Insert(ctx, &model.MediaAsset{AssetId: assetID, OwnerId: authorID, StorageProvider: "test", BucketName: "test", ObjectKey: assetID, MimeType: "image/jpeg", FileSize: 1, Status: 3}); err != nil {
		t.Fatal(err)
	}
	base := time.Date(2090, 1, 1, 12, 0, 0, 0, time.UTC)
	addDraft := func(owner string) string {
		t.Helper()
		id := uuid.NewString()
		postIDs = append(postIDs, id)
		if _, err := model.NewPostDraftModel(conn).Insert(ctx, &model.PostDraft{
			DraftId: id, AuthorId: owner, Visibility: uint64(domain.VisibilityPrivate), DraftVersion: 1,
			Title: "draft " + id, DocumentId: domain.DocumentIDFor("draft"), TagNamesJson: "[]",
		}); err != nil {
			t.Fatal(err)
		}
		return id
	}
	addPost := func(owner string, status domain.LifecycleStatus, visibility domain.Visibility) (string, string) {
		t.Helper()
		id, revisionID := uuid.NewString(), ""
		postIDs = append(postIDs, id)
		row := &model.Post{PostId: id, AuthorId: owner, LifecycleStatus: uint64(status), Visibility: uint64(visibility), AvailabilityStatus: domain.AvailabilityNormal, PostVersion: 1}
		if status == domain.LifecyclePublished {
			revisionID = uuid.NewString()
			revisionIDs = append(revisionIDs, revisionID)
			row.PublishedRevisionId = sql.NullString{String: revisionID, Valid: true}
			row.PostVersion = 2
			row.RevisionSequence = 1
			row.FirstPublishedAt, row.LastPublishedAt = sql.NullTime{Time: base, Valid: true}, sql.NullTime{Time: base, Valid: true}
		}
		if status == domain.LifecycleDeleted {
			row.DeletedAt = sql.NullTime{Time: base, Valid: true}
		}
		if _, err := model.NewPostModel(conn).Insert(ctx, row); err != nil {
			t.Fatal(err)
		}
		if _, err := conn.ExecCtx(ctx, "UPDATE post SET created_at=?,updated_at=? WHERE post_id=UUID_TO_BIN(?)", base, base, id); err != nil {
			t.Fatal(err)
		}
		if revisionID != "" {
			if _, err := model.NewPostRevisionModel(conn).Insert(ctx, &model.PostRevision{RevisionId: revisionID, PostId: id, RevisionNumber: 1, SourceDraftVersion: 1, Title: "published " + id, CoverAssetId: sql.NullString{String: assetID, Valid: true}, DocumentId: domain.DocumentIDFor(`{"schemaVersion":1,"blocks":[]}`), PublishedAt: base}); err != nil {
				t.Fatal(err)
			}
			postID, _ := domain.ParsePostID(id)
			revision, _ := domain.ParseRevisionID(revisionID)
			author, _ := domain.ParseUserID(owner)
			if err := conn.TransactCtx(ctx, func(ctx context.Context, tx sqlx.Session) error {
				return respository.NewPostCardRepository().ApplyPublication(ctx, tx, respository.PostCardPublication{PostID: postID, RevisionID: revision, AuthorID: author, PostVersion: 2})
			}); err != nil {
				t.Fatal(err)
			}
		}
		return id, revisionID
	}
	p1, r1 := addPost(authorID, domain.LifecyclePublished, domain.VisibilityPublic)
	p2, r2 := addPost(authorID, domain.LifecyclePublished, domain.VisibilityPublic)
	private, privateRevision := addPost(authorID, domain.LifecyclePublished, domain.VisibilityPrivate)
	draftID := addDraft(authorID)
	addPost(authorID, domain.LifecycleDeleted, domain.VisibilityPrivate)
	addDraft(uuid.NewString())
	editID := uuid.NewString()
	postIDs = append(postIDs, editID)
	if _, err := model.NewPostDraftModel(conn).Insert(ctx, &model.PostDraft{DraftId: editID, AuthorId: authorID, Visibility: 1, PostId: sql.NullString{String: p1, Valid: true}, BaseRevisionId: sql.NullString{String: r1, Valid: true}, DraftVersion: 2, Title: "edited", DocumentId: domain.DocumentIDFor("edit"), TagNamesJson: "[]"}); err != nil {
		t.Fatal(err)
	}
	for id, count := range map[string]uint64{p1: 7, p2: 3} {
		if _, err := model.NewPostStatsModel(conn).Insert(ctx, &model.PostStats{PostId: id, LikeCount: count}); err != nil {
			t.Fatal(err)
		}
	}
	topicName := "travel-" + uuid.NewString()
	addTag := func(name string, status uint64) string {
		t.Helper()
		id := uuid.NewString()
		tagIDs = append(tagIDs, id)
		if _, err := model.NewTagModel(conn).Insert(ctx, &model.Tag{TagId: id, NormalizedName: name, DisplayName: name, Status: status, CreatedBy: authorID}); err != nil {
			t.Fatal(err)
		}
		return id
	}
	topicID := addTag(topicName, 1)
	literalTopicID := addTag(topicName+"%", 1)
	addTag(topicName+"-hidden", 2)
	for _, revisionID := range []string{r1, r2, privateRevision} {
		if _, err := model.NewPostRevisionTagModel(conn).Insert(ctx, &model.PostRevisionTag{RevisionId: revisionID, TagId: topicID, TagNameSnapshot: topicName}); err != nil {
			t.Fatal(err)
		}
		if _, err := conn.ExecCtx(ctx, "UPDATE post_revision_tag SET created_at=? WHERE revision_id=? AND tag_id=?", base, revisionID, topicID); err != nil {
			t.Fatal(err)
		}
	}
	requestCtx := context.WithValue(context.WithValue(ctx, "userId", authorID), "sessionId", "test")
	readService := &svc.ServiceContext{DB: summaryOnlyConn{SqlConn: conn}}
	mine := NewListMyPostsLogic(requestCtx, readService)
	first, err := mine.ListMyPosts(&types.ListMyPostsRequest{Limit: 2})
	if err != nil {
		t.Fatal(err)
	}
	second, err := mine.ListMyPosts(&types.ListMyPostsRequest{Limit: 2, Cursor: first.NextCursor})
	if err != nil {
		t.Fatal(err)
	}
	if !first.HasMore || second.HasMore || len(first.Items) != 2 || len(second.Items) != 1 {
		t.Fatalf("creator pages = %+v %+v", first, second)
	}
	seen := map[string]bool{}
	for _, item := range append(first.Items, second.Items...) {
		if item.Title != "published "+item.PostId {
			t.Fatalf("draft affected published title %s", item.Title)
		}
		if seen[item.PostId] {
			t.Fatal("creator cursor repeated a post")
		}
		seen[item.PostId] = true
		if item.HasUnpublishedChanges != (item.PostId == p1) {
			t.Fatalf("unpublished changes: %+v", item)
		}
	}
	if !seen[p1] || !seen[p2] || !seen[private] || seen[draftID] {
		t.Fatalf("creator list included wrong author or state: %v", seen)
	}
	drafts, err := mine.ListMyPosts(&types.ListMyPostsRequest{Status: "draft", Limit: 1})
	if err != nil || len(drafts.Items) != 1 || !drafts.HasMore {
		t.Fatalf("draft page: %+v %v", drafts, err)
	}
	more, err := mine.ListMyPosts(&types.ListMyPostsRequest{Status: "draft", Limit: 1, Cursor: drafts.NextCursor})
	if err != nil || len(more.Items) != 1 || more.HasMore {
		t.Fatalf("draft page two: %+v %v", more, err)
	}
	byID := map[string]types.CreatorPostCard{drafts.Items[0].DraftId: drafts.Items[0], more.Items[0].DraftId: more.Items[0]}
	if byID[editID].Title != "edited" || byID[editID].PostId != p1 || byID[draftID].Title != "draft "+draftID || byID[draftID].PostId != "" {
		t.Fatalf("draft list: %+v", byID)
	}
	if _, err := mine.ListMyPosts(&types.ListMyPostsRequest{Status: "published", Cursor: first.NextCursor}); ecode.FromError(err) != ecode.InvalidCursor {
		t.Fatalf("cross-filter cursor=%v", err)
	}
	feed := NewListPostsLogic(ctx, readService)
	page1, err := feed.ListPosts(&types.ListPostsRequest{Limit: 1})
	if err != nil {
		t.Fatal(err)
	}
	page2, err := feed.ListPosts(&types.ListPostsRequest{Limit: 1, Cursor: page1.NextCursor})
	if err != nil {
		t.Fatal(err)
	}
	expected := []string{p1, p2}
	sort.Sort(sort.Reverse(sort.StringSlice(expected)))
	if len(page1.Items) != 1 || len(page2.Items) != 1 || page1.Items[0].PostId != expected[0] || page2.Items[0].PostId != expected[1] {
		t.Fatalf("public tied-time pagination=%+v %+v", page1, page2)
	}
	tagPage1, err := feed.ListPosts(&types.ListPostsRequest{TagId: topicID, Limit: 1})
	if err != nil {
		t.Fatal(err)
	}
	tagPage2, err := feed.ListPosts(&types.ListPostsRequest{TagId: topicID, Limit: 1, Cursor: tagPage1.NextCursor})
	if err != nil {
		t.Fatal(err)
	}
	if len(tagPage1.Items) != 1 || len(tagPage2.Items) != 1 || tagPage1.Items[0].PostId == tagPage2.Items[0].PostId || tagPage2.HasMore {
		t.Fatalf("topic pages=%+v %+v", tagPage1, tagPage2)
	}
	batch := NewBatchGetPostCardsLogic(requestCtx, readService)
	batchData, err := batch.BatchGetPostCards(&types.BatchGetPostCardsRequest{PostIds: []string{p2, p1, private, uuid.NewString()}})
	if err != nil || len(batchData.Items) != 2 || batchData.Items[0].PostId != p2 || batchData.Items[1].PostId != p1 || batchData.Items[1].LikeCount != 7 || batchData.Items[0].TagsStatus != "ready" || batchData.Items[0].StatsStatus != "ready" {
		t.Fatalf("batch=%+v %v", batchData, err)
	}
	degraded, err := NewBatchGetPostCardsLogic(requestCtx, &svc.ServiceContext{DB: summaryOnlyConn{SqlConn: conn, failStats: true}}).BatchGetPostCards(&types.BatchGetPostCardsRequest{PostIds: []string{p1}})
	if err != nil || len(degraded.Items) != 1 || degraded.Items[0].StatsStatus != "unavailable" || degraded.Items[0].Title == "" {
		t.Fatalf("counts failure hid card=%+v %v", degraded, err)
	}
	tags, err := NewSearchTagsLogic(ctx, readService).SearchTags(&types.SearchTagsRequest{Keyword: "#" + strings.ToUpper(topicName)})
	if err != nil || len(tags.Items) != 2 {
		t.Fatalf("normalized topic search=%+v %v", tags, err)
	}
	tags, err = NewSearchTagsLogic(ctx, readService).SearchTags(&types.SearchTagsRequest{Keyword: topicName + "%"})
	if err != nil || len(tags.Items) != 1 || tags.Items[0].Id != literalTopicID {
		t.Fatalf("literal topic search=%+v %v", tags, err)
	}
	change := func(db sqlx.SqlConn, id string, version uint64, visibility string) (*types.ChangePostVisibilityData, error) {
		return NewChangePostVisibilityLogic(requestCtx, &svc.ServiceContext{DB: db}).ChangePostVisibility(&types.ChangePostVisibilityRequest{PostId: id, ExpectedPostVersion: version, Visibility: visibility})
	}
	if result, err := change(failVisibilityConn{conn}, p1, 2, "private"); err == nil || result != nil {
		t.Fatal("card write failure returned success")
	}
	postRow, _ := model.NewPostModel(conn).FindOne(ctx, p1)
	cardRow, _ := model.NewPostCardProjectionModel(conn).FindOne(ctx, p1)
	if postRow.PostVersion != 2 || postRow.Visibility != 1 || cardRow.Visibility != 1 {
		t.Fatal("visibility transaction did not roll back")
	}
	changed, err := change(conn, p1, 2, "private")
	if err != nil || changed.PostVersion != 3 {
		t.Fatalf("visibility=%+v %v", changed, err)
	}
	unchanged, err := change(conn, p1, 3, "private")
	if err != nil || unchanged.PostVersion != 3 || unchanged.UpdatedAt != changed.UpdatedAt {
		t.Fatalf("visibility no-op=%+v %v", unchanged, err)
	}
	if _, err := NewGetPostLogic(ctx, &svc.ServiceContext{DB: conn}).GetPost(&types.GetPostRequest{PostId: p1}); !errors.Is(err, domain.ErrPostNotVisible) {
		t.Fatalf("private detail=%v", err)
	}
	batchData, err = batch.BatchGetPostCards(&types.BatchGetPostCardsRequest{PostIds: []string{p1, p2}})
	if err != nil || len(batchData.Items) != 1 || batchData.Items[0].PostId != p2 {
		t.Fatalf("private card persisted=%+v %v", batchData, err)
	}
	var wg sync.WaitGroup
	changes := make(chan error, 2)
	for _, visibility := range []string{"private", "followers"} {
		wg.Add(1)
		go func(value string) { defer wg.Done(); _, err := change(conn, p2, 2, value); changes <- err }(visibility)
	}
	wg.Wait()
	close(changes)
	successes, conflicts := 0, 0
	for err := range changes {
		if err == nil {
			successes++
		} else if errors.Is(err, domain.ErrPostVersionConflict) {
			conflicts++
		} else {
			t.Fatal(err)
		}
	}
	if successes != 1 || conflicts != 1 {
		t.Fatalf("visibility race success=%d conflicts=%d", successes, conflicts)
	}
	if _, err := change(conn, p2, 3, "public"); err != nil {
		t.Fatal(err)
	}
	newRevisionID := uuid.NewString()
	revisionIDs = append(revisionIDs, newRevisionID)
	if _, err := model.NewPostRevisionModel(conn).Insert(ctx, &model.PostRevision{RevisionId: newRevisionID, PostId: p2, RevisionNumber: 2, SourceDraftVersion: 1, Title: "new publication", CoverAssetId: sql.NullString{String: assetID, Valid: true}, DocumentId: domain.DocumentIDFor(`{"schemaVersion":1,"blocks":[]}`), PublishedAt: base.Add(time.Second)}); err != nil {
		t.Fatal(err)
	}
	if _, err := conn.ExecCtx(ctx, "UPDATE post SET published_revision_id=?,revision_sequence=2,post_version=5,last_published_at=? WHERE post_id=UUID_TO_BIN(?)", newRevisionID, base.Add(time.Second), p2); err != nil {
		t.Fatal(err)
	}
	if _, err := change(conn, p2, 5, "private"); err != nil {
		t.Fatal(err)
	}
	postID, _ := domain.ParsePostID(p2)
	revisionID, _ := domain.ParseRevisionID(newRevisionID)
	author, _ := domain.ParseUserID(authorID)
	if err := conn.TransactCtx(ctx, func(ctx context.Context, tx sqlx.Session) error {
		return respository.NewPostCardRepository().ApplyPublication(ctx, tx, respository.PostCardPublication{PostID: postID, RevisionID: revisionID, AuthorID: author, PostVersion: 5})
	}); err != nil {
		t.Fatal(err)
	}
	cardRow, err = model.NewPostCardProjectionModel(conn).FindOne(ctx, p2)
	if err != nil || cardRow.RevisionId != newRevisionID || cardRow.Visibility != 3 || cardRow.SourcePostVersion != 6 {
		t.Fatalf("pending publication after visibility=%+v %v", cardRow, err)
	}
	if _, err := change(conn, p2, 6, "public"); err != nil {
		t.Fatal(err)
	}
	removed, err := feed.ListPosts(&types.ListPostsRequest{TagId: topicID})
	if err != nil || len(removed.Items) != 0 {
		t.Fatalf("historical topic membership leaked=%+v %v", removed, err)
	}
}
