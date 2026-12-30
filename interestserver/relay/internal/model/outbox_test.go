package model

import (
	"database/sql"
	"errors"
	"os"
	"strings"
	"testing"

	"github.com/go-sql-driver/mysql"
)

func TestMySQLOutbox(t *testing.T) {
	dsn := os.Getenv("INTEREST_MODEL_TEST_DSN")
	if dsn == "" {
		t.Skip("set INTEREST_MODEL_TEST_DSN to run against MySQL")
	}
	cfg, err := mysql.ParseDSN(dsn)
	if err != nil {
		t.Fatal(err)
	}
	ctx := t.Context()
	s, err := NewCountOutboxModel(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if other, err := NewCountOutboxModel(ctx, cfg); err == nil {
		other.Close()
		t.Fatal("two dispatchers acquired the same lock")
	}
	// 临时表只在模型持有的会话内可见，不修改实际的待投递行。
	conn := s.(*countOutboxModel).conn
	var name, ddl string
	if err := conn.QueryRowContext(ctx, "SHOW CREATE TABLE count_outbox").Scan(&name, &ddl); err != nil {
		t.Fatal(err)
	}
	if _, err := conn.ExecContext(ctx, strings.Replace(ddl, "CREATE TABLE", "CREATE TEMPORARY TABLE", 1)); err != nil {
		t.Fatal(err)
	}
	if _, err := conn.ExecContext(ctx, `INSERT INTO count_outbox(id,payload) VALUES (1,'{}'),(2,'{}'),(3,'{}')`); err != nil {
		t.Fatal(err)
	}
	rows, err := s.Pending(ctx, 1, 1)
	if err != nil || len(rows) != 1 || rows[0].ID != 2 {
		t.Fatalf("page=%v err=%v", rows, err)
	}
	for range 2 {
		if err := s.MarkPublished(ctx, []uint64{1, 3}); err != nil {
			t.Fatal(err)
		}
	}
	rows, err = s.Pending(ctx, 0, 10)
	if err != nil || len(rows) != 1 || rows[0].ID != 2 {
		t.Fatalf("pending=%v err=%v", rows, err)
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Pending(ctx, 0, 1); !errors.Is(err, sql.ErrConnDone) {
		t.Fatalf("read after close: %v", err)
	}
	next, err := NewCountOutboxModel(ctx, cfg)
	if err != nil {
		t.Fatalf("reacquire outbox lock after shutdown: %v", err)
	}
	if err := next.Close(); err != nil {
		t.Fatal(err)
	}
}
