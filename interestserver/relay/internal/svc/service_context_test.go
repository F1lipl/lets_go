package svc

import (
	"database/sql"
	"os"
	"path/filepath"
	"testing"

	"interestserver/relay/internal/config"
)

func TestCanalConfig(t *testing.T) {
	path := filepath.Join(t.TempDir(), "mysql")
	c := config.CanalConfig{PasswordFile: path, ServerID: 1001}
	if _, err := canalConfig(c); err == nil {
		t.Fatal("expected missing file error")
	}
	if err := os.WriteFile(path, []byte("test-value\r\n"), 0600); err != nil {
		t.Fatal(err)
	}
	cfg, err := canalConfig(c)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Password != "test-value" || cfg.ServerID != c.ServerID || cfg.Dump.ExecutionPath != "" {
		t.Fatal("unexpected Canal configuration")
	}
}

func TestCanalMySQL(t *testing.T) {
	if os.Getenv("INTEREST_CANAL_TEST") != "1" {
		t.Skip("set INTEREST_CANAL_TEST=1 to check local MySQL")
	}
	cfg, err := config.Load("../../etc/relay.yaml")
	if err != nil {
		t.Fatal(err)
	}
	m, err := outboxConfig(cfg.Canal)
	if err != nil {
		t.Fatal(err)
	}
	// 用独立测试会话验证回写能力，避免与投递模型的调度锁竞争。
	db, err := sql.Open("mysql", m.FormatDSN())
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err := db.ExecContext(t.Context(), "UPDATE count_outbox SET published_at=NOW(6) WHERE 1=0"); err != nil {
		t.Fatal(err)
	}
	c, err := NewCanal(cfg.Canal)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	pos, err := c.GetMasterPos()
	if err != nil || pos.Name == "" || pos.Pos < 4 {
		t.Fatalf("position=%v err=%v", pos, err)
	}
}
