package retry

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"io"
	"net"
	"syscall"
	"time"

	"github.com/go-sql-driver/mysql"
)

// MySQLReadPolicy retries a standalone, repeatable read once. Pass the same
// bounded context to Do and the query. Never retry an individual statement
// inside a transaction with this policy.
func MySQLReadPolicy() Policy {
	return Policy{
		Retryable:       isTransientMySQLRead,
		MaxAttempts:     2,
		InitialInterval: 20 * time.Millisecond,
	}
}

func isTransientMySQLRead(err error) bool {
	if err == nil || errors.Is(err, sql.ErrNoRows) ||
		errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		return false
	}

	if e, ok := errors.AsType[*mysql.MySQLError](err); ok {
		switch e.Number {
		case 1205, 1213: // lock wait timeout, deadlock
			return true
		case 2006, 2013: // server gone away, connection lost
			return true
		default:
			return false
		}
	}

	if e, ok := errors.AsType[net.Error](err); ok && e.Timeout() {
		return true
	}
	return errors.Is(err, driver.ErrBadConn) || errors.Is(err, mysql.ErrInvalidConn) ||
		errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF) ||
		errors.Is(err, syscall.ECONNRESET) || errors.Is(err, syscall.ECONNABORTED) ||
		errors.Is(err, syscall.ECONNREFUSED) || errors.Is(err, syscall.EPIPE)
}
