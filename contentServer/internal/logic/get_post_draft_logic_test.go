package logic

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"

	"contentserver/internal/domain"
	"contentserver/internal/ecode"
	"contentserver/internal/types"

	"github.com/google/uuid"
)

func draftReadFixture(t *testing.T) (*fakePostReadQueries, domain.UserID) {
	t.Helper()
	author, _ := domain.ParseUserID(uuid.NewString())
	post, err := domain.NewPost(author, domain.VisibilityPrivate)
	if err != nil {
		t.Fatal(err)
	}
	body := `{"schemaVersion":1,"blocks":[{"blockId":"b1","blockType":"paragraph","text":"draft text"}],"extension":{"future":true}}`
	id := domain.DocumentIDFor(body)
	draftID, _ := domain.NewDraftID()
	post.LifecycleStatus = domain.LifecyclePublished
	return &fakePostReadQueries{
		documents: testDocumentStore{id: body},
		post:      post,
		draft: &domain.PostDraft{
			DraftID: draftID, AuthorID: author, PostID: post.PostID, Title: "saved title", Summary: "saved summary", Version: 7,
			DocumentID: id, TagNames: []string{"旅行"}, UpdatedAt: time.Now().UTC(),
		},
	}, author
}

func TestReadPostDraftReturnsStoredDocumentAndVersions(t *testing.T) {
	queries, author := draftReadFixture(t)
	assetID, _ := domain.ParseAssetID(uuid.NewString())
	queries.draft.Cover = &domain.Cover{AssetID: assetID, FocusX: 0.25, FocusY: 0.75, CropStyle: "square"}
	queries.post.LifecycleStatus = domain.LifecyclePublished
	queries.post.Version = 4
	data, err := readPostDraft(context.Background(), queries, queries, nil, queries.draft.DraftID, author, queries.documents)
	if err != nil {
		t.Fatal(err)
	}
	if data.Status != "draft" || data.Visibility != "private" || data.Title != "saved title" ||
		data.PostVersion != 4 || data.DraftVersion != 7 || !data.HasCover || data.Cover.AssetId != assetID.String() ||
		data.Cover.FocusX != 0.25 || data.Cover.FocusY != 0.75 || data.Cover.CropStyle != "square" ||
		data.UpdatedAt != queries.draft.UpdatedAt.Format(time.RFC3339Nano) || len(data.TagNames) != 1 {
		t.Fatalf("draft data = %+v", data)
	}
	wire, err := json.Marshal(data)
	if err != nil {
		t.Fatal(err)
	}
	var body map[string]json.RawMessage
	if err := json.Unmarshal(wire, &body); err != nil {
		t.Fatal(err)
	}
	if string(body["document"]) != queries.documents[queries.draft.DocumentID] {
		t.Fatalf("stored document changed or became a string: %s", body["document"])
	}
	if _, exists := body["mediaAssets"]; exists {
		t.Fatal("draft response coupled to image metadata")
	}
	if queries.postReads != 1 || queries.draftReads != 1 || queries.revisionReads != 0 || queries.tagReads != 0 || queries.countReads != 0 {
		t.Fatalf("unnecessary read: %+v", queries)
	}
	queries.draft.Cover, queries.draft.TagNames = nil, nil
	data, err = readPostDraft(context.Background(), queries, queries, nil, queries.draft.DraftID, author, queries.documents)
	if err != nil || data.HasCover || data.Cover.AssetId != "" || data.TagNames == nil || len(data.TagNames) != 0 {
		t.Fatalf("empty optional content = %+v, err = %v", data, err)
	}
}

func TestReadPostDraftChecksPostBeforeLoadingBody(t *testing.T) {
	for _, tc := range []struct {
		name string
		set  func(*fakePostReadQueries, *domain.UserID)
		want error
	}{
		{"missing post", func(q *fakePostReadQueries, _ *domain.UserID) { q.postErr = domain.ErrPostNotFound }, domain.ErrPostNotFound},
		{"different author", func(_ *fakePostReadQueries, id *domain.UserID) { *id, _ = domain.ParseUserID(uuid.NewString()) }, domain.ErrPostOperationNotAllowed},
		{"deleted post", func(q *fakePostReadQueries, _ *domain.UserID) { q.post.LifecycleStatus = domain.LifecycleDeleted }, domain.ErrPostAlreadyDeleted},
	} {
		t.Run(tc.name, func(t *testing.T) {
			queries, author := draftReadFixture(t)
			tc.set(queries, &author)
			data, err := readPostDraft(context.Background(), queries, queries, nil, queries.draft.DraftID, author, queries.documents)
			if data != nil || !errors.Is(err, tc.want) || queries.draftReads != 1 {
				t.Fatalf("read = %+v, err = %v, body reads = %d", data, err, queries.draftReads)
			}
		})
	}
}

func TestReadPostDraftHandlesMissingOrMismatchedDraft(t *testing.T) {
	queries, author := draftReadFixture(t)
	queries.draftErr = domain.ErrDraftNotFound
	if data, err := readPostDraft(context.Background(), queries, queries, nil, queries.draft.DraftID, author, queries.documents); data != nil || !errors.Is(err, domain.ErrDraftNotFound) {
		t.Fatalf("missing draft = %+v, %v", data, err)
	}
	queries.draftErr = errors.New("database read unavailable")
	if data, err := readPostDraft(context.Background(), queries, queries, nil, queries.draft.DraftID, author, queries.documents); data != nil || !errors.Is(err, queries.draftErr) {
		t.Fatalf("draft read failure = %+v, %v", data, err)
	}
	queries.draftErr = nil
	queries.draft.PostID, _ = domain.ParsePostID(uuid.NewString())
	if data, err := readPostDraft(context.Background(), queries, queries, nil, queries.draft.DraftID, author, queries.documents); data != nil || err == nil {
		t.Fatalf("mismatched draft = %+v, %v", data, err)
	}
}

func TestGetPostDraftRejectsInvalidInputBeforeDatabaseRead(t *testing.T) {
	ctx := context.Background()
	if _, err := NewGetPostDraftLogic(ctx, nil).GetPostDraft(nil); ecode.FromError(err) != ecode.InvalidRequest {
		t.Fatalf("nil request = %v", err)
	}
	if _, err := NewGetPostDraftLogic(ctx, nil).GetPostDraft(&types.GetPostDraftRequest{}); ecode.FromError(err) != ecode.RequestIdentityInvalid {
		t.Fatalf("missing current user = %v", err)
	}
	ctx = context.WithValue(context.WithValue(ctx, "userId", uuid.NewString()), "sessionId", "test")
	if _, err := NewGetPostDraftLogic(ctx, nil).GetPostDraft(&types.GetPostDraftRequest{DraftId: "invalid"}); !errors.Is(err, domain.ErrInvalidDraftID) {
		t.Fatalf("invalid post ID = %v", err)
	}
}

func TestStandaloneDraftReadDoesNotLoadPost(t *testing.T) {
	q, author := draftReadFixture(t)
	q.draft.PostID = domain.PostID{}
	q.draft.Visibility = domain.VisibilityPublic
	data, err := readPostDraft(context.Background(), q, nil, nil, q.draft.DraftID, author, q.documents)
	if err != nil || data.PostId != "" || data.DraftId != q.draft.DraftID.String() || data.PostVersion != 0 || q.postReads != 0 {
		t.Fatalf("standalone draft: %+v %v", data, err)
	}
}
