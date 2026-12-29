package documentstore

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"

	"contentserver/internal/domain"
)

const maxDocumentBytes = 4 << 20

type Store interface {
	Put(context.Context, string, string) error
	Get(context.Context, string) (string, error)
}

// Directory expects every instance to use the same persistent filesystem.
type Directory struct{ root string }

func NewDirectory(root string) (*Directory, error) {
	if !filepath.IsAbs(root) {
		return nil, errors.New("CONTENT_DOCUMENT_ROOT must be an absolute directory path")
	}
	info, err := os.Stat(root)
	if err != nil {
		return nil, fmt.Errorf("open document directory: %w", err)
	}
	if !info.IsDir() {
		return nil, errors.New("document root must be a directory")
	}
	return &Directory{root: root}, nil
}

func (d *Directory) Put(ctx context.Context, id, document string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if len(document) == 0 || len(document) > maxDocumentBytes || domain.DocumentIDFor(document) != id {
		return errors.New("invalid document bytes or ID")
	}
	dir := filepath.Join(d.root, id[:2])
	if err := os.MkdirAll(dir, 0o750); err != nil {
		return err
	}
	file, err := os.CreateTemp(dir, ".document-*")
	if err != nil {
		return err
	}
	defer os.Remove(file.Name())
	if _, err := file.WriteString(document); err != nil {
		_ = file.Close()
		return err
	}
	syncErr := file.Sync()
	if err := errors.Join(syncErr, file.Close()); err != nil {
		return err
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	// Concurrent writers of the same ID always write the same bytes.
	if err := os.Rename(file.Name(), filepath.Join(dir, id+".json")); err != nil {
		// Windows may refuse to replace a file currently open by another
		// request. Only accept the existing immutable document if identical.
		if runtime.GOOS == "windows" {
			if stored, readErr := d.Get(ctx, id); readErr == nil && stored == document {
				return nil
			}
		}
		return err
	}
	if runtime.GOOS == "linux" {
		// Persist both the new filename and the shard directory entry before SQL can reference it.
		if err := syncDirectory(dir); err != nil {
			return err
		}
		return syncDirectory(d.root)
	}
	return nil
}

func syncDirectory(path string) error {
	dir, err := os.Open(path)
	if err != nil {
		return err
	}
	return errors.Join(dir.Sync(), dir.Close())
}

func (d *Directory) Get(ctx context.Context, id string) (string, error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}
	if !domain.ValidDocumentID(id) {
		return "", errors.New("invalid document ID")
	}
	file, err := os.Open(filepath.Join(d.root, id[:2], id+".json"))
	if err != nil {
		return "", err
	}
	defer file.Close()
	data, err := io.ReadAll(io.LimitReader(file, maxDocumentBytes+1))
	if err != nil {
		return "", err
	}
	document := string(data)
	if len(data) > maxDocumentBytes || domain.DocumentIDFor(document) != id {
		return "", errors.New("stored document does not match its ID")
	}
	return document, ctx.Err()
}
