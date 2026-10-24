package domain

import (
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
)

func TestPostCurrentPublicRevision(t *testing.T) {
	postID, _ := ParsePostID(uuid.NewString())
	authorID, _ := ParseUserID(uuid.NewString())
	currentID, _ := ParseRevisionID(uuid.NewString())
	base := Post{
		PostID: postID, AuthorID: authorID, LifecycleStatus: LifecyclePublished,
		Visibility: VisibilityPublic, AvailabilityStatus: AvailabilityNormal,
		PublishedRevisionID: &currentID, Version: 3,
	}
	got, err := base.CurrentPublicRevision()
	if err != nil || got != currentID {
		t.Fatalf("CurrentPublicRevision() = %v, %v", got, err)
	}
	private := base
	private.Visibility = VisibilityPrivate
	if _, err := private.CurrentPublicRevision(); !errors.Is(err, ErrPostNotVisible) {
		t.Fatalf("private post: %v", err)
	}
	deleted := base
	deleted.LifecycleStatus = LifecycleDeleted
	now := time.Now()
	deleted.DeletedAt = &now
	if _, err := deleted.CurrentPublicRevision(); !errors.Is(err, ErrPostNotFound) {
		t.Fatalf("deleted post: %v", err)
	}
	draft := base
	draft.LifecycleStatus = LifecycleDraft
	if _, err := draft.CurrentPublicRevision(); !errors.Is(err, ErrPostNotPublished) {
		t.Fatalf("draft post: %v", err)
	}
}

func TestAuthorCanReadDraftIndependentOfPublicVisibility(t *testing.T) {
	author, _ := ParseUserID(uuid.NewString())
	other, _ := ParseUserID(uuid.NewString())
	post, err := NewPost(author, VisibilityPrivate)
	if err != nil {
		t.Fatal(err)
	}
	for _, status := range []LifecycleStatus{LifecycleDraft, LifecyclePublished} {
		post.LifecycleStatus = status
		post.AvailabilityStatus = AvailabilityHidden
		if err := post.CanReadDraft(author); err != nil {
			t.Fatalf("author reading status %v: %v", status, err)
		}
	}
	post.Visibility = VisibilityPublic
	if err := post.CanReadDraft(other); !errors.Is(err, ErrPostOperationNotAllowed) {
		t.Fatalf("different author reading public post draft: %v", err)
	}
	post.LifecycleStatus = LifecycleDeleted
	if err := post.CanReadDraft(author); !errors.Is(err, ErrPostAlreadyDeleted) {
		t.Fatalf("deleted draft: %v", err)
	}
	post.LifecycleStatus = LifecyclePublished
	now := time.Now()
	post.DeletedAt = &now
	if err := post.CanReadDraft(author); !errors.Is(err, ErrPostAlreadyDeleted) {
		t.Fatalf("draft with deletion timestamp: %v", err)
	}
}
