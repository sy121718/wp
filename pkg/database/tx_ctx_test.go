package database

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

	"go_wp/pkg/database/txctx"
	"go_wp/pkg/task"

	"gorm.io/gorm"
	"gorm.io/gorm/callbacks"
	"gorm.io/gorm/clause"
	"gorm.io/gorm/schema"
)

// txCtxModel 只用于验证「查询走了哪条连接」，不参与表结构。
type txCtxModel struct {
	ID   uint
	Name string
}

// ===== 假驱动：可提交/可回滚的空转事务 =====

var fakeDriverSeq atomic.Int64

func fakeDriverName(t *testing.T) string {
	t.Helper()
	name := fmt.Sprintf("dbtxctxtest%d", fakeDriverSeq.Add(1))
	sql.Register(name, fakeDriver{})
	return name
}

type fakeDialector struct{}

func (fakeDialector) Name() string { return "dbtxctxtest" }
func (fakeDialector) Initialize(db *gorm.DB) error {
	callbacks.RegisterDefaultCallbacks(db, &callbacks.Config{})
	return nil
}
func (fakeDialector) Migrator(*gorm.DB) gorm.Migrator                { return nil }
func (fakeDialector) DataTypeOf(*schema.Field) string                { return "" }
func (fakeDialector) DefaultValueOf(*schema.Field) clause.Expression { return nil }
func (fakeDialector) BindVarTo(w clause.Writer, _ *gorm.Statement, _ any) {
	_ = w.WriteByte('?')
}
func (fakeDialector) QuoteTo(w clause.Writer, s string) { _, _ = w.WriteString(s) }
func (fakeDialector) Explain(string, ...any) string     { return "" }
func (fakeDialector) SavePoint(*gorm.DB, string) error  { return nil }
func (fakeDialector) RollbackTo(*gorm.DB, string) error { return nil }

type fakeDriver struct{}

func (fakeDriver) Open(string) (driver.Conn, error) { return fakeConn{}, nil }

type fakeConn struct{}

type fakeTx struct{ *fakeConn }

func (fakeConn) Prepare(string) (driver.Stmt, error) { return fakeStmt{}, nil }
func (fakeConn) Close() error                        { return nil }
func (fakeConn) Begin() (driver.Tx, error)           { return fakeTx{&fakeConn{}}, nil }
func (c fakeConn) BeginTx(context.Context, driver.TxOptions) (driver.Tx, error) {
	return fakeTx{&c}, nil
}
func (fakeConn) Ping(context.Context) error { return nil }
func (fakeTx) Commit() error                { return nil }
func (fakeTx) Rollback() error              { return nil }

type fakeStmt struct{}

func (fakeStmt) Close() error  { return nil }
func (fakeStmt) NumInput() int { return -1 }
func (fakeStmt) Exec([]driver.Value) (driver.Result, error) {
	return driver.RowsAffected(1), nil
}
func (fakeStmt) Query([]driver.Value) (driver.Rows, error) { return fakeRows{}, nil }

type fakeRows struct{}

func (fakeRows) Columns() []string              { return []string{"ok"} }
func (fakeRows) Close() error                   { return nil }
func (fakeRows) Next(dest []driver.Value) error { return io.EOF }

// newFakeTxDB 返回一个把连接池换成真实 *sql.Tx 的 gorm 句柄：
// rls.ScopeTx 要求 tx.Statement.ConnPool 断言成 *sql.Tx，这里满足该前置条件。
func newFakeTxDB(t *testing.T) *gorm.DB {
	t.Helper()
	sqlDB, err := sql.Open(fakeDriverName(t), "")
	if err != nil {
		t.Fatalf("打开空转连接失败: %v", err)
	}
	t.Cleanup(func() { _ = sqlDB.Close() })

	rawTx, err := sqlDB.Begin()
	if err != nil {
		t.Fatalf("开启空转事务失败: %v", err)
	}
	t.Cleanup(func() { _ = rawTx.Rollback() })

	base, err := gorm.Open(fakeDialector{}, &gorm.Config{SkipDefaultTransaction: true})
	if err != nil {
		t.Fatalf("构造空转 gorm 句柄失败: %v", err)
	}
	conn := base.Session(&gorm.Session{})
	conn.Statement.DB = conn
	conn.Statement.ConnPool = rawTx
	return conn
}

// recordingPool 记录被执行的 SQL；err 非 nil 时全部失败，用于区分「走了哪条连接」。
type recordingPool struct {
	mu      sync.Mutex
	queries []string
	err     error
}

func (p *recordingPool) PrepareContext(context.Context, string) (*sql.Stmt, error) {
	return nil, p.err
}

func (p *recordingPool) ExecContext(_ context.Context, query string, _ ...interface{}) (sql.Result, error) {
	p.mu.Lock()
	p.queries = append(p.queries, query)
	p.mu.Unlock()
	if p.err != nil {
		return nil, p.err
	}
	return driver.RowsAffected(1), nil
}

func (p *recordingPool) QueryContext(context.Context, string, ...interface{}) (*sql.Rows, error) {
	return nil, p.err
}

func (p *recordingPool) QueryRowContext(context.Context, string, ...interface{}) *sql.Row {
	return &sql.Row{}
}

func (p *recordingPool) BeginTx(context.Context, *sql.TxOptions) (*sql.Tx, error) {
	return nil, p.err
}

func (p *recordingPool) recorded() []string {
	p.mu.Lock()
	defer p.mu.Unlock()
	return append([]string(nil), p.queries...)
}

func newRecordingDB(t *testing.T, pool *recordingPool) *gorm.DB {
	t.Helper()
	db, err := gorm.Open(fakeDialector{}, &gorm.Config{ConnPool: pool, SkipDefaultTransaction: true})
	if err != nil {
		t.Fatalf("构造记录型句柄失败: %v", err)
	}
	return db
}

// ===== 上下文传播与回退 =====

func TestTxCtxRoundTrip(t *testing.T) {
	if _, _, ok := ActiveTx(context.Background()); ok {
		t.Fatal("空 ctx 不应有活跃事务")
	}
	if InTx(context.Background()) {
		t.Fatal("空 ctx 的 InTx 应为 false")
	}

	tx := newFakeTxDB(t)
	ctx := WithTxCtx(context.Background(), tx, "6f8b1b0e-0000-4000-8000-000000000001")

	gotTx, gotPID, ok := ActiveTx(ctx)
	if !ok {
		t.Fatal("应能取回活跃事务")
	}
	if gotTx != tx {
		t.Fatal("应取回同一个事务句柄")
	}
	if gotPID != "6f8b1b0e-0000-4000-8000-000000000001" {
		t.Fatalf("projectID 应原样带回，实际 %q", gotPID)
	}
	if !InTx(ctx) {
		t.Fatal("InTx 应为 true")
	}
}

func TestTxCtxNilSafety(t *testing.T) {
	if _, _, ok := txctx.Active(nil); ok {
		t.Fatal("nil ctx 不应有活跃事务")
	}
	if txctx.InTx(nil) {
		t.Fatal("nil ctx 的 InTx 应为 false")
	}
	// nil tx 不应把 ctx 变成「在事务中」。
	ctx := WithTxCtx(context.Background(), nil, "pid")
	if InTx(ctx) {
		t.Fatal("nil 事务不应被登记")
	}
	// nil ctx 传入 WithTxCtx 不应 panic。
	ctx2 := WithTxCtx(nil, newFakeTxDB(t), "pid")
	if !InTx(ctx2) {
		t.Fatal("nil ctx 应按 Background 处理并登记事务")
	}
}

func TestDBPrefersActiveTx(t *testing.T) {
	tx := newFakeTxDB(t)
	fallbackPool := &recordingPool{err: errors.New("不应走 fallback")}
	fallback := newRecordingDB(t, fallbackPool)

	ctx := WithTxCtx(context.Background(), tx, "")
	got := DB(ctx, fallback)
	if got == nil {
		t.Fatal("DB 应返回句柄")
	}
	if got.Statement.ConnPool != tx.Statement.ConnPool {
		t.Fatal("存在活跃事务时应走事务连接，而不是 fallback")
	}
}

func TestDBFallsBackWhenNoTx(t *testing.T) {
	pool := &recordingPool{}
	fallback := newRecordingDB(t, pool)

	ctx := context.Background()
	got := DB(ctx, fallback)
	if got == nil {
		t.Fatal("DB 应返回 fallback")
	}
	if err := got.Exec("UPDATE t SET x = 1").Error; err != nil {
		t.Fatalf("fallback 应可执行: %v", err)
	}
	if len(pool.recorded()) != 1 {
		t.Fatalf("应记录 1 条 SQL，实际 %v", pool.recorded())
	}
	// 必须把 ctx 绑上去，否则下游会丢掉取消与值。
	if got.Statement.Context != ctx {
		t.Fatal("DB 应把 ctx 绑到 fallback 上")
	}
}

func TestDBNilFallback(t *testing.T) {
	if got := DB(context.Background(), nil); got != nil {
		t.Fatal("无事务且 fallback 为 nil 时应返回 nil")
	}
	// 有事务时 fallback 为 nil 也必须给出事务句柄。
	tx := newFakeTxDB(t)
	ctx := WithTxCtx(context.Background(), tx, "")
	if got := DB(ctx, nil); got == nil {
		t.Fatal("有事务时不应因 fallback 为 nil 而返回 nil")
	}
}

func TestQueryUsesActiveTx(t *testing.T) {
	txPool := &recordingPool{}
	tx := newRecordingDB(t, txPool)
	fallbackPool := &recordingPool{err: errors.New("fallback 不应被使用")}
	fallback := newRecordingDB(t, fallbackPool)

	ctx := WithTxCtx(context.Background(), tx, "")
	err := Query[txCtxModel](ctx, fallback).Exec(ctx, "UPDATE tx_ctx_model SET name = ?", "x")
	if err != nil {
		t.Fatalf("事务内查询应成功: %v", err)
	}
	if got := txPool.recorded(); len(got) != 1 || !strings.Contains(got[0], "UPDATE tx_ctx_model") {
		t.Fatalf("SQL 应走事务连接，实际 %v", got)
	}
	if got := fallbackPool.recorded(); len(got) != 0 {
		t.Fatalf("不应走 fallback，实际 %v", got)
	}
}

func TestQueryFallsBackWithoutTx(t *testing.T) {
	pool := &recordingPool{}
	fallback := newRecordingDB(t, pool)

	ctx := context.Background()
	if err := Query[txCtxModel](ctx, fallback).Exec(ctx, "UPDATE tx_ctx_model SET name = ?", "y"); err != nil {
		t.Fatalf("无事务时应走 fallback 并成功: %v", err)
	}
	if got := pool.recorded(); len(got) != 1 {
		t.Fatalf("应记录 1 条 SQL，实际 %v", got)
	}
}

// 无事务且 fallback 为 nil 时，Query 不得 panic（拿到的是可调用的查询对象，
// 终端方法自行返回错误）。
func TestQueryNilConnDoesNotPanic(t *testing.T) {
	defer func() {
		if rec := recover(); rec != nil {
			t.Fatalf("Query 在无连接时不得 panic: %v", rec)
		}
	}()
	q := Query[txCtxModel](context.Background(), nil)
	if q == nil {
		t.Fatal("Query 应返回非 nil 查询对象")
	}
}

// ===== WithTx 与 AfterCommit 的联调 =====

func TestWithTxRunsAfterCommitOnSuccess(t *testing.T) {
	db := newFakeTxDB(t)

	var hookRan atomic.Int32
	var inTxInside atomic.Bool

	got, err := WithTx(context.Background(), db, func(tx *gorm.DB) (string, error) {
		inTxInside.Store(InTx(tx.Statement.Context))
		// fn 拿到的 ctx 里必须已经挂上事务与提交后作用域。
		if !task.AfterCommit(tx.Statement.Context, func() { hookRan.Add(1) }) {
			return "", errors.New("回调内应能登记 AfterCommit")
		}
		return "value", nil
	})
	if err != nil {
		t.Fatalf("WithTx 应成功: %v", err)
	}
	if got != "value" {
		t.Fatalf("应带回结果，实际 %q", got)
	}
	if !inTxInside.Load() {
		t.Fatal("回调内 InTx(tx.Statement.Context) 应为 true")
	}
	if hookRan.Load() != 1 {
		t.Fatalf("提交后应触发 1 次回调，实际 %d", hookRan.Load())
	}
}

func TestWithTxDiscardsAfterCommitOnFailure(t *testing.T) {
	db := newFakeTxDB(t)
	boom := errors.New("业务失败")

	var hookRan atomic.Int32
	got, err := WithTx(context.Background(), db, func(tx *gorm.DB) (string, error) {
		task.AfterCommit(tx.Statement.Context, func() { hookRan.Add(1) })
		return "half", boom
	})
	if !errors.Is(err, boom) {
		t.Fatalf("应原样返回业务错误，实际 %v", err)
	}
	if got != "" {
		t.Fatalf("失败时应返回零值，实际 %q", got)
	}
	if hookRan.Load() != 0 {
		t.Fatalf("回滚后不得触发提交后回调，实际 %d", hookRan.Load())
	}
}

// 嵌套 WithTx：只有最外层 COMMIT 才触发一次回调。
func TestWithTxNestedFiresOnceOnOuterCommit(t *testing.T) {
	db := newFakeTxDB(t)

	var hookRan atomic.Int32
	_, err := WithTx(context.Background(), db, func(outer *gorm.DB) (string, error) {
		task.AfterCommit(outer.Statement.Context, func() { hookRan.Add(1) })
		inner, ierr := WithTx(outer.Statement.Context, outer, func(inner *gorm.DB) (string, error) {
			task.AfterCommit(inner.Statement.Context, func() { hookRan.Add(1) })
			return "inner", nil
		})
		if ierr != nil {
			return "", ierr
		}
		if inner != "inner" {
			return "", fmt.Errorf("内层结果丢失: %q", inner)
		}
		return "outer", nil
	})
	if err != nil {
		t.Fatalf("嵌套事务应成功: %v", err)
	}
	if hookRan.Load() != 2 {
		t.Fatalf("两个回调都应在最外层提交后各触发一次，实际 %d", hookRan.Load())
	}
}

// Runner.Go 在 WithTx 事务内投递：提交后才执行。
func TestWithTxBackgroundRunsAfterCommit(t *testing.T) {
	db := newFakeTxDB(t)
	var ran atomic.Int32
	runner := task.NewRunner(task.RunnerOptions{OnError: func(err error) { t.Errorf("不应有错误: %v", err) }})

	_, err := WithTx(context.Background(), db, func(tx *gorm.DB) (struct{}, error) {
		runner.Go(tx.Statement.Context, func(context.Context) error {
			ran.Add(1)
			return nil
		})
		if ran.Load() != 0 {
			t.Error("提交前不得执行")
		}
		return struct{}{}, nil
	})
	if err != nil {
		t.Fatalf("WithTx 应成功: %v", err)
	}
	if err := runner.Wait(context.Background()); err != nil {
		t.Fatalf("排空失败: %v", err)
	}
	if ran.Load() != 1 {
		t.Fatalf("提交后应执行 1 次，实际 %d", ran.Load())
	}
}
