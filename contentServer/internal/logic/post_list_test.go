package logic

import (
	"contentserver/internal/domain"
	"contentserver/internal/ecode"
	"contentserver/internal/types"
	"context"
	"github.com/google/uuid"
	"strings"
	"testing"
	"time"
)

func TestPostCursorPreservesPositionAndListScope(t *testing.T) {
	id := uuid.NewString()
	position := domain.PostListPosition{At: time.Now().UTC().Truncate(time.Millisecond), ID: id}
	encoded := encodePostCursor("mine", "author:draft", position)
	decoded, err := decodePostCursor(encoded, "mine", "author:draft")
	if err != nil || decoded.ID != id || !decoded.At.Equal(position.At) {
		t.Fatalf("cursor roundtrip = %+v, %v", decoded, err)
	}
	for _, tc := range []struct{ raw, scope, filter string }{
		{encoded, "public", ""}, {encoded, "mine", "other:draft"}, {encoded, "mine", "author:published"},
		{"not-json", "public", ""}, {strings.Repeat("x", 1025), "public", ""},
		{encodePostCursor("public", "", domain.PostListPosition{ID: id}), "public", ""},
	} {
		if _, err := decodePostCursor(tc.raw, tc.scope, tc.filter); ecode.FromError(err) != ecode.InvalidCursor {
			t.Fatalf("invalid cursor accepted: %+v, %v", tc, err)
		}
	}
}

func TestBatchCardsRejectCanonicalDuplicatesBeforeRead(t *testing.T) {
	id := uuid.NewString()
	_, err := NewBatchGetPostCardsLogic(context.Background(), nil).BatchGetPostCards(&types.BatchGetPostCardsRequest{PostIds: []string{id, strings.ToUpper(id)}})
	if ecode.FromError(err) != ecode.InvalidBatchPostIDs {
		t.Fatalf("canonical duplicate = %v", err)
	}
}
