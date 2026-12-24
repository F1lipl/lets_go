package retry

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"syscall"
	"testing"
	"testing/synctest"
	"time"

	"github.com/go-sql-driver/mysql"
)

func TestMySQLReadPolicy(t *testing.T) {
	p := MySQLReadPolicy()
	for _, err := range []error{
		driver.ErrBadConn, mysql.ErrInvalidConn, io.EOF, io.ErrUnexpectedEOF,
		&net.OpError{Op: "read", Err: syscall.ECONNRESET}, os.ErrDeadlineExceeded,
		&mysql.MySQLError{Number: 1205}, &mysql.MySQLError{Number: 1213},
		&mysql.MySQLError{Number: 2006}, &mysql.MySQLError{Number: 2013},
	} {
		if !p.Retryable(fmt.Errorf("read: %w", err)) {
			t.Errorf("expected retry for %v", err)
		}
	}
	for _, err := range []error{
		sql.ErrNoRows, sql.ErrConnDone, context.Canceled, context.DeadlineExceeded,
		&mysql.MySQLError{Number: 1040}, &mysql.MySQLError{Number: 1062},
		&mysql.MySQLError{Number: 1064}, errors.New("scan failed"),
	} {
		if p.Retryable(fmt.Errorf("read: %w", err)) {
			t.Errorf("unexpected retry for %v", err)
		}
	}
}

func TestMySQLReadAttempts(t *testing.T) {
	for _, tc := range []struct {
		name          string
		first, second error
		wantCalls     int
		wantErr       error
	}{
		{"recovered", driver.ErrBadConn, nil, 2, nil},
		{"limit", io.EOF, mysql.ErrInvalidConn, 2, mysql.ErrInvalidConn},
		{"missing", sql.ErrNoRows, nil, 1, sql.ErrNoRows},
		{"missing on retry", io.EOF, sql.ErrNoRows, 2, sql.ErrNoRows},
	} {
		t.Run(tc.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				calls := 0
				start := time.Now()
				_, err := Do(t.Context(), MySQLReadPolicy(), func() (int, error) {
					calls++
					if calls == 1 {
						return 0, tc.first
					}
					return 1, tc.second
				})
				if calls != tc.wantCalls || err != tc.wantErr {
					t.Fatalf("calls=%d err=%v", calls, err)
				}
				if wait := time.Since(start); calls == 2 && (wait < 13*time.Millisecond || wait > 27*time.Millisecond) {
					t.Fatalf("unexpected delay: %v", wait)
				}
			})
		})
	}
}

func TestMySQLReadDeadlineDuringBackoff(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		ctx, cancel := context.WithTimeout(t.Context(), time.Millisecond)
		defer cancel()
		calls := 0
		_, err := Do(ctx, MySQLReadPolicy(), func() (int, error) {
			calls++
			return 0, driver.ErrBadConn
		})
		if calls != 1 || !errors.Is(err, context.DeadlineExceeded) {
			t.Fatalf("calls=%d err=%v", calls, err)
		}
	})
}
