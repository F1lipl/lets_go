package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"os"
	"os/signal"
	"strings"
	"time"

	"contentserver/internal/config"
	"contentserver/internal/documentstore"
	"contentserver/internal/domain"

	_ "github.com/go-sql-driver/mysql"
	"github.com/google/uuid"
	"github.com/zeromicro/go-zero/core/conf"
)

func main() {
	path := flag.String("f", "etc/content-api.yaml", "content configuration")
	flag.Parse()
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	if err := run(ctx, *path); err != nil {
		log.Fatal(err)
	}
}

func run(ctx context.Context, path string) error {
	var c config.Config
	if err := conf.Load(path, &c, conf.UseEnv()); err != nil {
		return err
	}
	store, err := documentstore.Open(c.Kvrocks, strings.TrimSpace(os.Getenv("CONTENT_DOCUMENT_ROOT")))
	if err != nil {
		return err
	}
	dsn := os.Getenv("CONTENT_DB_DSN")
	if dsn == "" {
		return fmt.Errorf("CONTENT_DB_DSN must be configured")
	}
	db, err := sql.Open("mysql", dsn)
	if err != nil {
		return fmt.Errorf("invalid content database configuration")
	}
	defer db.Close()
	for _, target := range []struct{ table, key string }{
		{"post_draft", "post_id"},
		{"post_revision", "revision_id"},
	} {
		if err := backfill(ctx, db, store, target.table, target.key); err != nil {
			return fmt.Errorf("migrate %s documents: %w", target.table, err)
		}
	}
	return nil
}

func backfill(ctx context.Context, db *sql.DB, store documentstore.Store, table, key string) error {
	var inline bool
	if err := db.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM information_schema.COLUMNS WHERE TABLE_SCHEMA=DATABASE() AND TABLE_NAME=? AND COLUMN_NAME='document_json')", table).Scan(&inline); err != nil {
		return err
	}
	bodyColumn := "NULL"
	if inline {
		bodyColumn = "CAST(document_json AS CHAR CHARACTER SET utf8mb4)"
	}
	// Table and key are selected from the two fixed pairs in run.
	selectPage := fmt.Sprintf("SELECT %s, document_id, %s FROM %s WHERE %s>? ORDER BY %s LIMIT 32", key, bodyColumn, table, key, key)
	update := fmt.Sprintf("UPDATE %s SET document_id=?, updated_at=updated_at WHERE %s=? AND SHA2(CAST(document_json AS CHAR CHARACTER SET utf8mb4),256)=?", table, key)
	if table == "post_revision" {
		update = fmt.Sprintf("UPDATE %s SET document_id=? WHERE %s=? AND SHA2(CAST(document_json AS CHAR CHARACTER SET utf8mb4),256)=?", table, key)
	}
	var after string
	count := 0
	for {
		dbCtx, cancel := context.WithTimeout(ctx, 30*time.Second)
		batch, err := readPage(dbCtx, db, selectPage, after)
		cancel()
		if err != nil {
			return err
		}
		if len(batch) == 0 {
			log.Printf("%s: verified %d document references", table, count)
			return nil
		}
		for _, row := range batch {
			if err := migrateRow(ctx, db, store, update, row); err != nil {
				// Keep the paging cursor in its original database representation.
				displayID := row.key
				if key == "post_id" && len(row.key) == 16 {
					displayID = uuid.UUID([]byte(row.key)).String()
				}
				return fmt.Errorf("row %s: %w", displayID, err)
			}
			after = row.key
			count++
		}
	}
}

type documentRow struct {
	key      string
	id, body sql.NullString
}

func readPage(ctx context.Context, db *sql.DB, query, after string) ([]documentRow, error) {
	rows, err := db.QueryContext(ctx, query, after)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var batch []documentRow
	for rows.Next() {
		var row documentRow
		if err := rows.Scan(&row.key, &row.id, &row.body); err != nil {
			return nil, err
		}
		batch = append(batch, row)
	}
	return batch, rows.Err()
}

func migrateRow(ctx context.Context, db *sql.DB, store documentstore.Store, update string, row documentRow) error {
	if !row.body.Valid {
		_, err := store.Get(ctx, row.id.String)
		return err
	}
	document := row.body.String
	if !strings.HasPrefix(strings.TrimSpace(document), "{") || !json.Valid([]byte(document)) {
		return fmt.Errorf("legacy document is not a JSON object")
	}
	id := domain.DocumentIDFor(document)
	if err := store.Put(ctx, id, document); err != nil {
		return err
	}
	stored, err := store.Get(ctx, id)
	if err != nil {
		return err
	}
	if stored != document {
		return fmt.Errorf("copied document differs from the original")
	}
	if row.id.Valid && row.id.String == id {
		return nil
	}
	result, err := db.ExecContext(ctx, update, id, row.key, id)
	if err != nil {
		return err
	}
	n, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if n != 1 {
		return fmt.Errorf("legacy document changed during migration")
	}
	return nil
}
