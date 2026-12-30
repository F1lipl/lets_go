package model

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"sync"

	"github.com/go-sql-driver/mysql"
)

type Row struct {
	ID      uint64
	Payload []byte
}

type CountOutboxModel interface {
	Pending(ctx context.Context, after uint64, limit int) ([]Row, error)
	MarkPublished(ctx context.Context, ids []uint64) error
	Close() error
}

// countOutboxModel 用同一条 MySQL 连接持有调度锁、读取待投递行和批量确认。
// 连接断开时不能沿用旧的调度状态，调用方需重新获取锁并扫描。
type countOutboxModel struct {
	mu   sync.Mutex // 同一条连接上必须读完当前结果集，才能执行下一条语句。
	db   *sql.DB
	conn *sql.Conn
}

func NewCountOutboxModel(ctx context.Context, cfg *mysql.Config) (CountOutboxModel, error) {
	connector, err := mysql.NewConnector(cfg)
	if err != nil {
		return nil, err
	}
	db := sql.OpenDB(connector)
	db.SetMaxOpenConns(1)
	db.SetMaxIdleConns(0)
	conn, err := db.Conn(ctx)
	if err != nil {
		return nil, errors.Join(err, db.Close())
	}
	m := &countOutboxModel{db: db, conn: conn}
	var acquired int
	if err := conn.QueryRowContext(ctx, "SELECT GET_LOCK(CONCAT('count-outbox:', DATABASE()), 0)").Scan(&acquired); err != nil {
		return nil, errors.Join(fmt.Errorf("acquire outbox lock: %w", err), m.Close())
	}
	if acquired != 1 {
		return nil, errors.Join(errors.New("another relay is already dispatching this outbox"), m.Close())
	}
	return m, nil
}

func (s *countOutboxModel) Close() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	// 专用连接池不保留空闲连接，归还时 MySQL 会释放命名锁。
	err := s.conn.Close()
	if errors.Is(err, sql.ErrConnDone) {
		err = nil
	}
	return errors.Join(err, s.db.Close())
}

func (s *countOutboxModel) Pending(ctx context.Context, after uint64, limit int) ([]Row, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	rows, err := s.conn.QueryContext(ctx, `SELECT id,payload FROM count_outbox
        WHERE published_at IS NULL AND id > ? ORDER BY id LIMIT ?`, after, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var result []Row
	for rows.Next() {
		var r Row
		if err := rows.Scan(&r.ID, &r.Payload); err != nil {
			return nil, err
		}
		result = append(result, r)
	}
	return result, rows.Err()
}

func (s *countOutboxModel) MarkPublished(ctx context.Context, ids []uint64) error {
	if len(ids) == 0 {
		return nil
	}
	args := make([]any, len(ids))
	for i, id := range ids {
		args[i] = id
	}
	query := `UPDATE count_outbox SET published_at=NOW(6)
        WHERE published_at IS NULL AND id IN (?` + strings.Repeat(",?", len(ids)-1) + ")"
	s.mu.Lock()
	defer s.mu.Unlock()
	_, err := s.conn.ExecContext(ctx, query, args...)
	return err
}
