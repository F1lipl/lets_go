package domain

import (
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
)

func TestPublishSnapshotAndRules(t *testing.T) {
	author, _ := ParseUserID(uuid.NewString())
	post, _ := NewPost(author, VisibilityPublic)
	asset, _ := NewAssetID()
	draftID, _ := NewDraftID()
	draft := &PostDraft{DraftID: draftID, AuthorID: author, Version: 3, Cover: &Cover{AssetID: asset}, DocumentID: DocumentIDFor(`{"blocks":[]}`)}
	id, _ := NewRevisionID()
	now := time.Now()
	revision, err := post.Publish(author, draft, id, now)
	if err != nil {
		t.Fatal(err)
	}
	if post.Version != 1 || post.RevisionSequence != 1 || revision.SourceDraftVersion != 3 || post.LifecycleStatus != LifecyclePublished {
		t.Fatal("incorrect publication state")
	}
	draft.Cover.FocusX = 0.75
	draft.DocumentID = DocumentIDFor(`{"blocks":[{}]}`)
	if revision.Cover.FocusX != 0 || revision.DocumentID != DocumentIDFor(`{"blocks":[]}`) {
		t.Fatal("snapshot changed with draft")
	}
	first := *post.FirstPublishedAt
	secondID, _ := NewRevisionID()
	draft.DocumentID = DocumentIDFor(`{"blocks":[]}`)
	draft.PostID = post.PostID
	draft.BaseRevisionID = secondID
	if _, err := post.Publish(author, draft, secondID, now); !errors.Is(err, ErrPostVersionConflict) {
		t.Fatalf("stale base: %v", err)
	}
	draft.BaseRevisionID = id
	second, err := post.Publish(author, draft, secondID, now.Add(time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	if second.RevisionNumber != 2 || !post.FirstPublishedAt.Equal(first) {
		t.Fatal("republish did not preserve first publication")
	}
	post.LifecycleStatus = LifecycleDeleted
	if _, err := post.Publish(author, draft, secondID, now); !errors.Is(err, ErrPostAlreadyDeleted) {
		t.Fatalf("deleted post: %v", err)
	}
}
