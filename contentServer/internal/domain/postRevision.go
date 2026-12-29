package domain

import "time"

type PostRevision struct {
	RevisionId         RevisionID
	PostId             PostID
	RevisionNumber     uint64
	SourceDraftVersion uint64
	BlockCount         uint64
	ImageCount         uint64
	TagNames           []string
	Title              string
	Summary            string
	Cover              *Cover
	DocumentID         string
	PublishedAt        time.Time
}

func CreateNewPostRevision(id RevisionID, postID PostID, revisionNumber uint64, title string, summary string, cover *Cover, documentID string, now time.Time) *PostRevision {
	if cover != nil {
		cover = new(*cover)
	}
	return &PostRevision{
		RevisionId:     id,
		PostId:         postID,
		RevisionNumber: revisionNumber,
		Title:          title,
		Summary:        summary,
		Cover:          cover,
		DocumentID:     documentID,
		PublishedAt:    now,
	}
}
