package schedule

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"fmt"
	"io"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/callbacks"
	"gorm.io/gorm/clause"
	"gorm.io/gorm/schema"
)

var (
	schedStubSeq  atomic.Int64
	schedStubMu   sync.Mutex
	schedStubLogs []schedStubCall
)

type schedStubCall struct {
	query  string
	ctxErr error
}

func resetSchedStubLogs() {
	schedStubMu.Lock()
	schedStubLogs = nil
	schedStubMu.Unlock()
}

func getSchedStubLogs() []schedStubCall {
	schedStubMu.Lock()
	defer schedStubMu.Unlock()
	return append([]schedStubCall(nil), schedStubLogs...)
}

type schedStubDialector struct{}

func (schedStubDialector) Name() string { return "schedstub" }
func (schedStubDialector) Initialize(db *gorm.DB) error {
	callbacks.RegisterDefaultCallbacks(db, &callbacks.Config{})
	return nil
}
func (schedStubDialector) Migrator(*gorm.DB) gorm.Migrator                { return nil }
func (schedStubDialector) DataTypeOf(*schema.Field) string                { return "" }
func (schedStubDialector) DefaultValueOf(*schema.Field) clause.Expression { return nil }
func (schedStubDialector) BindVarTo(w clause.Writer, _ *gorm.Statement, _ any) {
	_ = w.WriteByte('?')
}
func (schedStubDialector) QuoteTo(w clause.Writer, s string) { _, _ = w.WriteString(s) }
func (schedStubDialector) Explain(string, ...any) string     { return "" }
func (schedStubDialector) SavePoint(*gorm.DB, string) error  { return nil }
func (schedStubDialector) RollbackTo(*gorm.DB, string) error { return nil }

type schedStubDriver struct{}

func (schedStubDriver) Open(string) (driver.Conn, error) { return schedStubConn{}, nil }

type schedStubConn struct{}

func (schedStubConn) Prepare(query string) (driver.Stmt, error) {
	return schedStubStmt{query: query}, nil
}
func (schedStubConn) Close() error              { return nil }
func (schedStubConn) Begin() (driver.Tx, error) { return nil, errors.New("unused") }
func (schedStubConn) Ping(context.Context) error {
	return nil
}

type schedStubStmt struct{ query string }

func (schedStubStmt) Close() error                               { return nil }
func (schedStubStmt) NumInput() int                              { return -1 }
func (schedStubStmt) Exec([]driver.Value) (driver.Result, error) { return driver.RowsAffected(1), nil }
func (schedStubStmt) Query([]driver.Value) (driver.Rows, error) {
	return &schedStubRows{val: true}, nil
}

func (s schedStubStmt) ExecContext(ctx context.Context, _ []driver.NamedValue) (driver.Result, error) {
	schedStubMu.Lock()
	schedStubLogs = append(schedStubLogs, schedStubCall{query: s.query, ctxErr: ctx.Err()})
	schedStubMu.Unlock()
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	return driver.RowsAffected(1), nil
}

func (s schedStubStmt) QueryContext(ctx context.Context, _ []driver.NamedValue) (driver.Rows, error) {
	schedStubMu.Lock()
	schedStubLogs = append(schedStubLogs, schedStubCall{query: s.query, ctxErr: ctx.Err()})
	schedStubMu.Unlock()
	if strings.Contains(s.query, "pg_advisory_unlock") && ctx.Err() != nil {
		return nil, ctx.Err()
	}
	return &schedStubRows{val: true}, nil
}

type schedStubRows struct {
	val  bool
	done bool
}

func (r *schedStubRows) Columns() []string { return []string{"ok"} }
func (r *schedStubRows) Close() error      { return nil }
func (r *schedStubRows) Next(dest []driver.Value) error {
	if r.done {
		return io.EOF
	}
	r.done = true
	dest[0] = r.val
	return nil
}

func newSchedStubDB(t *testing.T) *gorm.DB {
	t.Helper()
	name := fmt.Sprintf("schedstub%d", schedStubSeq.Add(1))
	sql.Register(name, schedStubDriver{})
	sqlDB, err := sql.Open(name, "")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = sqlDB.Close() })
	db, err := gorm.Open(schedStubDialector{}, &gorm.Config{
		ConnPool:               sqlDB,
		SkipDefaultTransaction: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	return db
}

func TestPgLockerUnlocksWithUncanceledCtx(t *testing.T) {
	resetSchedStubLogs()
	db := newSchedStubDB(t)
	locker := NewPostgresLocker(db)

	ctx, cancel := context.WithCancel(context.Background())
	acquired, err := locker.WithLock(ctx, 42, func(context.Context) error {
		cancel()
		return context.Canceled
	})
	if !acquired {
		t.Fatalf("应成功获取锁，err=%v", err)
	}

	var unlockCalls []schedStubCall
	for _, c := range getSchedStubLogs() {
		if strings.Contains(c.query, "pg_advisory_unlock") {
			unlockCalls = append(unlockCalls, c)
		}
	}
	if len(unlockCalls) != 1 {
		t.Fatalf("应执行 1 次 pg_advisory_unlock，实际 %d 次", len(unlockCalls))
	}
	if unlockCalls[0].ctxErr != nil {
		t.Fatalf("pg_advisory_unlock 必须脱离已取消 ctx，实际 ctxErr=%v", unlockCalls[0].ctxErr)
	}
}

func TestSchedulerFinishRunUsesUncanceledCtx(t *testing.T) {
	resetSchedStubLogs()
	db := newSchedStubDB(t)
	s := &Scheduler{db: db}

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	now := time.Now()
	s.finishRun(ctx, 99, now.Add(-time.Second), now, errors.New("canceled"))

	var updateCalls []schedStubCall
	for _, c := range getSchedStubLogs() {
		if strings.Contains(c.query, "UPDATE public.sys_schedule_runs") {
			updateCalls = append(updateCalls, c)
		}
	}
	if len(updateCalls) != 1 {
		t.Fatalf("应执行 1 次 finishRun UPDATE，实际 %d 次", len(updateCalls))
	}
	if updateCalls[0].ctxErr != nil {
		t.Fatalf("finishRun 必须脱离已取消 ctx，实际 ctxErr=%v", updateCalls[0].ctxErr)
	}
}
