package domain

import "time"

type Cover struct {
	AssetID   AssetID
	FocusX    float64
	FocusY    float64
	CropStyle string
}

type PostDocument struct {
	SchemaVersion uint64         `json:"schemaVersion"`
	Blocks        []ContentBlock `json:"blocks"`
}

type BlockType string

const (
	BlockParagraph BlockType = "paragraph"
	BlockHeading   BlockType = "heading"
	BlockImage     BlockType = "image"
)

func (t BlockType) Valid() bool {
	switch t {
	case BlockParagraph, BlockHeading, BlockImage:
		return true
	default:
		return false
	}
}

type ContentBlock struct {
	BlockID       string    `json:"blockId"`
	ParentBlockID string    `json:"parentBlockId,omitempty"`
	BlockType     BlockType `json:"blockType"`
	SortOrder     int64     `json:"sortOrder"`

	Title    string    `json:"title,omitempty"`
	Text     string    `json:"text,omitempty"`
	AssetIDs []AssetID `json:"assetIds,omitempty"`
}

type DraftAssetRef struct {
	BlockID   string
	AssetID   AssetID
	SortOrder uint64
}

type PostDraft struct {
	DraftID    DraftID
	AuthorID   UserID
	Visibility Visibility
	// Both IDs are zero for a new, unpublished draft.
	PostID         PostID
	BaseRevisionID RevisionID

	Title   string
	Summary string
	Cover   *Cover

	DocumentID string
	BlockCount uint64
	ImageCount uint64
	TagNames   []string
	AssetRefs  []DraftAssetRef // Transient index entries, derived when accepting new content.

	Version uint64

	CreatedAt time.Time
	UpdatedAt time.Time
}

func CreateNewPostDraft(author UserID, visibility Visibility, content *DraftContent, now time.Time) (*PostDraft, error) {
	if author.IsZero() {
		return nil, ErrInvalidUserID
	}
	if !visibility.Valid() {
		return nil, ErrInvalidVisibility
	}
	id, err := NewDraftID()
	if err != nil {
		return nil, err
	}
	draft := &PostDraft{DraftID: id, AuthorID: author, Visibility: visibility, CreatedAt: now}
	return draft.withContent(content, now)
}

func (draft *PostDraft) CheckVersion(actor UserID, expected uint64) error {
	if actor.IsZero() {
		return ErrInvalidUserID
	}
	if draft.AuthorID != actor {
		return ErrPostOperationNotAllowed
	}
	if expected == 0 {
		return ErrInvalidVersion
	}
	if expected != draft.Version {
		return ErrDraftVersionConflict
	}
	return nil
}

func (draft *PostDraft) Replace(actor UserID, expected uint64, content *DraftContent, now time.Time) (*PostDraft, error) {
	if err := draft.CheckVersion(actor, expected); err != nil {
		return nil, err
	}
	if draft.Version == ^uint64(0) {
		return nil, ErrInvalidVersion
	}
	return draft.withContent(content, now)
}

func (draft *PostDraft) withContent(content *DraftContent, now time.Time) (*PostDraft, error) {
	if content == nil || !ValidDocumentID(content.DocumentID) {
		return nil, ErrDraftContentInvalid
	}
	return &PostDraft{
		DraftID:        draft.DraftID,
		AuthorID:       draft.AuthorID,
		Visibility:     draft.Visibility,
		PostID:         draft.PostID,
		BaseRevisionID: draft.BaseRevisionID,
		Title:          content.Title,
		Summary:        content.Summary,
		Cover:          cloneCover(content.Cover),
		DocumentID:     content.DocumentID,
		BlockCount:     content.BlockCount,
		ImageCount:     content.ImageCount,
		TagNames:       append(make([]string, 0, len(content.TagNames)), content.TagNames...),
		AssetRefs:      append([]DraftAssetRef(nil), content.AssetRefs...),
		Version:        draft.Version + 1,
		CreatedAt:      draft.CreatedAt,
		UpdatedAt:      now,
	}, nil
}

// Stored document structure is validated when saving a new draft, not reparsed here.
func (draft *PostDraft) ValidateForPublish() error {
	if draft.Version == 0 {
		return ErrInvalidVersion
	}
	if draft.Cover == nil || draft.Cover.AssetID.IsZero() {
		return ErrDraftContentInvalid
	}
	if !ValidDocumentID(draft.DocumentID) {
		return ErrDraftContentInvalid
	}
	return nil
}
