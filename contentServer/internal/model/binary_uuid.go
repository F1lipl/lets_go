package model

import (
	"context"
	"database/sql"
	"fmt"
	"strings"

	"github.com/google/uuid"
	"github.com/zeromicro/go-zero/core/stores/sqlx"
)

// goctl maps both CHAR and BINARY columns to string. Keep raw UUID bytes
// inside the generated CRUD calls and expose canonical text to callers.
type generatedRows[T any] interface {
	Insert(context.Context, *T) (sql.Result, error)
	Update(context.Context, *T) error
	FindOne(context.Context, string) (*T, error)
	Delete(context.Context, string) error
}

type uuidModel[T any] struct {
	conn      sqlx.SqlConn
	table     string
	raw       generatedRows[T]
	fields    func(*T) []*string
	binaryKey bool
}

func binaryUUID(value string) (string, error) {
	id, err := uuid.Parse(value)
	if err != nil {
		return "", fmt.Errorf("invalid UUID: %w", err)
	}
	return string(id[:]), nil
}

func (m uuidModel[T]) key(id string) (string, error) {
	// post_revision uses a textual revision_id.
	if !m.binaryKey {
		return id, nil
	}
	return binaryUUID(id)
}

// Copy before converting so repeated writes never modify the caller's IDs.
func (m uuidModel[T]) encode(row T) (*T, error) {
	for _, field := range m.fields(&row) {
		raw, err := binaryUUID(*field)
		if err != nil {
			return nil, err
		}
		*field = raw
	}
	return &row, nil
}

func (m uuidModel[T]) decode(row *T, err error) (*T, error) {
	if err != nil {
		return nil, err
	}
	for _, field := range m.fields(row) {
		id, err := uuid.FromBytes([]byte(*field))
		if err != nil {
			return nil, fmt.Errorf("%s: decode UUID: %w", m.table, err)
		}
		*field = id.String()
	}
	return row, nil
}

func (m uuidModel[T]) Insert(ctx context.Context, data *T) (sql.Result, error) {
	row, err := m.encode(*data)
	if err != nil {
		return nil, err
	}
	return m.raw.Insert(ctx, row)
}

func (m uuidModel[T]) Update(ctx context.Context, data *T) error {
	row, err := m.encode(*data)
	if err != nil {
		return err
	}
	return m.raw.Update(ctx, row)
}

func (m uuidModel[T]) FindOne(ctx context.Context, id string) (*T, error) {
	key, err := m.key(id)
	if err != nil {
		return nil, err
	}
	return m.decode(m.raw.FindOne(ctx, key))
}

func (m uuidModel[T]) Delete(ctx context.Context, id string) error {
	key, err := m.key(id)
	if err != nil {
		return err
	}
	return m.raw.Delete(ctx, key)
}

// Custom queries convert only selected columns and bound arguments.
// Leave indexed columns untouched in WHERE and ORDER BY.
var uuidColumns = strings.NewReplacer(
	"`draft_id`", "BIN_TO_UUID(`draft_id`) AS `draft_id`",
	"`source_draft_id`", "BIN_TO_UUID(`source_draft_id`) AS `source_draft_id`",
	"`post_id`", "BIN_TO_UUID(`post_id`) AS `post_id`",
	"`author_id`", "BIN_TO_UUID(`author_id`) AS `author_id`",
)

func uuidMarks(marks string) string {
	return strings.ReplaceAll(marks, "?", "UUID_TO_BIN(?)")
}
