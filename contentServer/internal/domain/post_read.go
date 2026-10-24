package domain

import "time"

type PostListPosition struct {
	At time.Time
	ID string
}

// PostCard contains the compact published projection, never document JSON.
type PostCard struct {
	PostID             PostID
	RevisionID         RevisionID
	AuthorID           UserID
	Title              string
	Summary            string
	Cover              *Cover
	Visibility         Visibility
	AvailabilityStatus uint64
	PostVersion        uint64
	PublishedAt        time.Time
}

func (card PostCard) IsPublic() bool {
	return card.Visibility == VisibilityPublic && card.AvailabilityStatus == AvailabilityNormal
}

type CreatorPostSummary struct {
	Post                  *Post
	Title                 string
	Summary               string
	Cover                 *Cover
	DraftVersion          uint64
	PublishedDraftVersion uint64
	DraftUpdatedAt        time.Time
}

func (item CreatorPostSummary) HasUnpublishedChanges() bool {
	return item.Post.PublishedRevisionID == nil || item.DraftVersion != item.PublishedDraftVersion
}

func (item CreatorPostSummary) LastUpdatedAt() time.Time {
	if item.Post.UpdatedAt.After(item.DraftUpdatedAt) {
		return item.Post.UpdatedAt
	}
	return item.DraftUpdatedAt
}

type PublishedAsset struct {
	ID       AssetID
	MimeType string
	Width    int64
	Height   int64
}

type PublishedTag struct {
	ID   string
	Name string
}

type PostCounts struct {
	Likes     uint64
	Favorites uint64
	Comments  uint64
}

// CanReadDraft permits an author to reopen a draft, including the editable
// draft of an already published post. Public visibility does not expose drafts.
func (post *Post) CanReadDraft(actorID UserID) error {
	if post == nil {
		return ErrPostNotFound
	}
	if actorID.IsZero() {
		return ErrInvalidUserID
	}
	if post.AuthorID != actorID {
		return ErrPostOperationNotAllowed
	}
	if post.LifecycleStatus == LifecycleDeleted || post.DeletedAt != nil {
		return ErrPostAlreadyDeleted
	}
	if post.LifecycleStatus != LifecycleDraft && post.LifecycleStatus != LifecyclePublished {
		return ErrPostOperationNotAllowed
	}
	return nil
}

// CurrentPublicRevision selects the only version that a public read may display.
// The Post is authoritative; an asynchronously maintained card is not consulted.
func (post *Post) CurrentPublicRevision() (RevisionID, error) {
	if post == nil || post.LifecycleStatus == LifecycleDeleted || post.DeletedAt != nil {
		return RevisionID{}, ErrPostNotFound
	}
	if post.LifecycleStatus != LifecyclePublished || post.PublishedRevisionID == nil {
		return RevisionID{}, ErrPostNotPublished
	}
	if post.Visibility != VisibilityPublic || post.AvailabilityStatus != AvailabilityNormal {
		return RevisionID{}, ErrPostNotVisible
	}
	return *post.PublishedRevisionID, nil
}

func (revision *PostRevision) BelongsTo(postID PostID) bool {
	return revision != nil && revision.PostId == postID
}
