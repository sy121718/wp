package feature

import (
	"context"
	"database/sql"
	"fmt"
	"runtime"
	"strings"
	"testing"
	"time"

	"gorm.io/gorm"
)

// advisoryLockHolder 在独立连接上持「工程内容写锁」，用来制造真实的并发等待。
type advisoryLockHolder struct {
	conn *sql.Conn
	tx   *sql.Tx

	key string
}

func newAdvisoryLockHolder(ctx context.Context, t *testing.T, db *gorm.DB, projectID, kind, itemID string) (*advisoryLockHolder, error) {
	t.Helper()
	sqlDB, err := db.DB()
	if err != nil {
		return nil, err
	}
	conn, err := sqlDB.Conn(ctx)
	if err != nil {
		return nil, err
	}
	tx, err := conn.BeginTx(ctx, nil)
	if err != nil {
		_ = conn.Close()
		return nil, err
	}

	// 锁键必须与 rls.LockProjectContentWrite 完全一致，否则等锁观察不到。
	key := "content.write:" + strings.ToLower(strings.TrimSpace(projectID))
	if _, err := tx.ExecContext(ctx, "SELECT pg_advisory_xact_lock(hashtextextended($1, $2))", key, 0); err != nil {
		_ = tx.Rollback()
		_ = conn.Close()
		return nil, err
	}
	if _, err := tx.ExecContext(ctx, "UPDATE navigations SET kind = $1 WHERE id = $2", kind, itemID); err != nil {
		_ = tx.Rollback()
		_ = conn.Close()
		return nil, err
	}
	return &advisoryLockHolder{conn: conn, tx: tx, key: key}, nil
}

func (h *advisoryLockHolder) commit() error {
	if err := h.tx.Commit(); err != nil {
		return err
	}
	return h.conn.Close()
}

func (h *advisoryLockHolder) close() {
	_ = h.tx.Rollback()
	_ = h.conn.Close()
}

// waitForWaitingOnLock 轮询 pg_locks，确认本库本键上真的出现了等待者。
func waitForWaitingOnLock(ctx context.Context, t *testing.T, db *gorm.DB, key string) error {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for {
		var n int64

		err := db.Raw(`
			SELECT count(*) FROM pg_locks l
			WHERE l.locktype = 'advisory'
			  AND NOT l.granted
			  AND l.database = (SELECT oid FROM pg_database WHERE datname = current_database())
			  AND l.classid = (((hashtextextended($1, $2) >> 32) & 4294967295)::oid)
			  AND l.objid   = ((hashtextextended($1, $2) & 4294967295)::oid)
			  AND l.objsubid = 1`, key, 0).Scan(&n).Error
		if err != nil {
			return err
		}
		if n > 0 {
			return nil
		}
		if time.Now().After(deadline) {
			return fmt.Errorf("10s 内没有观察到本库本键（%s）的 advisory 等待者", key)
		}
		runtime.Gosched()
		time.Sleep(5 * time.Millisecond)
	}
}
