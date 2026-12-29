package domain

import (
	"errors"
	"github.com/google/uuid"
	"testing"
	"time"
)

func TestPostChangeVisibilityChecksVersionAndLifecycle(t *testing.T) {
	author, _ := ParseUserID(uuid.NewString())
	other, _ := ParseUserID(uuid.NewString())
	now := time.Now().UTC().Truncate(time.Millisecond)
	for _, tc := range []struct {
		name       string
		actor      UserID
		version    uint64
		visibility Visibility
		deleted    bool
		want       error
	}{
		{"other author", other, 1, VisibilityPrivate, false, ErrPostOperationNotAllowed},
		{"stale version", author, 2, VisibilityPrivate, false, ErrPostVersionConflict},
		{"missing version", author, 0, VisibilityPrivate, false, ErrInvalidVersion},
		{"invalid visibility", author, 1, 0, false, ErrInvalidVisibility},
		{"deleted", author, 1, VisibilityPrivate, true, ErrPostAlreadyDeleted},
	} {
		t.Run(tc.name, func(t *testing.T) {
			post, err := NewPost(author, VisibilityPublic)
			post.LifecycleStatus, post.Version = LifecyclePublished, 1
			if err != nil {
				t.Fatal(err)
			}
			if tc.deleted {
				post.LifecycleStatus = LifecycleDeleted
			}
			if err := post.ChangeVisibility(tc.actor, tc.version, tc.visibility, now); !errors.Is(err, tc.want) {
				t.Fatalf("got %v, want %v", err, tc.want)
			}
			if post.Version != 1 || post.Visibility != VisibilityPublic {
				t.Fatalf("failed change mutated post: %+v", post)
			}
		})
	}
	post, err := NewPost(author, VisibilityPublic)
	post.LifecycleStatus, post.Version = LifecyclePublished, 1
	if err != nil {
		t.Fatal(err)
	}
	initialUpdatedAt := post.UpdatedAt
	if err := post.ChangeVisibility(author, 1, VisibilityPublic, now); err != nil {
		t.Fatal(err)
	}
	if post.Version != 1 || !post.UpdatedAt.Equal(initialUpdatedAt) {
		t.Fatal("unchanged visibility advanced version or time")
	}
	if err := post.ChangeVisibility(author, 1, VisibilityPrivate, now); err != nil {
		t.Fatal(err)
	}
	if post.Version != 2 || post.Visibility != VisibilityPrivate || !post.UpdatedAt.Equal(now) {
		t.Fatalf("incorrect changed state: %+v", post)
	}
}
