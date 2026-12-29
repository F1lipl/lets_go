package logic

import (
	"context"
	"encoding/json"
	"errors"

	"contentserver/internal/documentstore"
	"contentserver/internal/domain"
	"contentserver/internal/ecode"
)

var errDocumentStoreMissing = errors.New("document storage is not configured")

func storeDraftDocument(ctx context.Context, store documentstore.Store, content *domain.DraftContent) error {
	if store == nil {
		return ecode.Wrap(ecode.DependencyUnavailable, errDocumentStoreMissing)
	}
	if err := store.Put(ctx, content.DocumentID, content.Document); err != nil {
		return ecode.Wrap(ecode.DependencyUnavailable, err)
	}
	return nil
}

func loadPostDocument(ctx context.Context, store documentstore.Store, id string) (json.RawMessage, error) {
	if store == nil {
		return nil, ecode.Wrap(ecode.DependencyUnavailable, errDocumentStoreMissing)
	}
	document, err := store.Get(ctx, id)
	if err != nil {
		return nil, ecode.Wrap(ecode.DependencyUnavailable, err)
	}
	if !json.Valid([]byte(document)) {
		return nil, errors.New("stored post document is invalid JSON")
	}
	return json.RawMessage(document), nil
}
