package rls

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"fmt"
	"io"
	"sync/atomic"
	"testing"

	"go_wp/pkg/database/txctx"
	"go_wp/pkg/task"

	"gorm.io/gorm"
	"gorm.io/gorm/callbacks"
	"gorm.io/gorm/clause"
	"gorm.io/gorm/schema"
)

const (
	pidA = "6f8b1b0e-0000-4000-8000-00000000000a"
	pidB = "6f8b1b0e-0000-4000-8000-00000000000b"
)

// ===== 假驱动：真实 *sql.Tx + 空转 conn，满足 ScopeTx 的 ConnPool 断言 =====

var scopeDriverSeq atomic.Int64

func scopeDriverName(t *testing.T) string {
	t.Helper()
	name := fmt.Sprintf("rlsscopetest%d", scopeDriverSeq.Add(1))
	sql.Register(name, scopeDriver{})
	return name
}

type scopeDialector struct{}

func (scopeDialector) Name() string { return "rlsscopetest" }
func (scopeDialector) Initialize(db *gorm.DB) error {
	callbacks.RegisterDefaultCallbacks(db, &callbacks.Config{})
	return nil
}
func (scopeDialector) Migrator(*gorm.DB) gorm.Migrator                { return nil }
func (scopeDialector) DataTypeOf(*schema.Field) string                { return "" }
func (scopeDialector) DefaultValueOf(*schema.Field) clause.Expression { return nil }
func (scopeDialector) BindVarTo(w clause.Writer, _ *gorm.Statement, _ any) {
	_ = w.WriteByte('?')
}
func (scopeDialector) QuoteTo(w clause.Writer, s string) { _, _ = w.WriteString(s) }
func (scopeDialector) Explain(string, ...any) string     { return "" }
func (scopeDialector) SavePoint(*gorm.DB, string) error  { return nil }
func (scopeDialector) RollbackTo(*gorm.DB, string) error { return nil }

type scopeDriver struct{}

func (scopeDriver) Open(string) (driver.Conn, error) { return scopeConn{}, nil }

type scopeConn struct{}

type scopeTx struct{ *scopeConn }

func (scopeConn) Prepare(string) (driver.Stmt, error) { return scopeStmt{}, nil }
func (scopeConn) Close() error                        { return nil }
func (scopeConn) Begin() (driver.Tx, error)           { return scopeTx{&scopeConn{}}, nil }
func (c scopeConn) BeginTx(context.Context, driver.TxOptions) (driver.Tx, error) {
	return scopeTx{&c}, nil
}
func (scopeConn) Ping(context.Context) error { return nil }
func (scopeTx) Commit() error                { return nil }
func (scopeTx) Rollback() error              { return nil }

type scopeStmt struct{}

func (scopeStmt) Close() error  { return nil }
func (scopeStmt) NumInput() int { return -1 }
func (scopeStmt) Exec([]driver.Value) (driver.Result, error) {
	return driver.RowsAffected(1), nil
}
func (scopeStmt) Query([]driver.Value) (driver.Rows, error) { return scopeRows{}, nil }

type scopeRows struct{}

func (scopeRows) Columns() []string              { return []string{"set_config"} }
func (scopeRows) Close() error                   { return nil }
func (scopeRows) Next(dest []driver.Value) error { return io.EOF }

// newScopeDB 返回把 ConnPool 换成真实 *sql.Tx 的 gorm 句柄。
//
// 事务提交/回滚由 gorm 的 Transaction 走 ConnPool 的 SavePoint/Begin 分支；
// 这里 ConnPool 已是 *sql.Tx，因此 Begin/SavePoint 都直接复用该事务。
func newScopeDB(t *testing.T) *gorm.DB {
	t.Helper()
	sqlDB, err := sql.Open(scopeDriverName(t), "")
	if err != nil {
		t.Fatalf("打开空转连接失败: %v", err)
	}
	t.Cleanup(func() { _ = sqlDB.Close() })

	rawTx, err := sqlDB.Begin()
	if err != nil {
		t.Fatalf("开启空转事务失败: %v", err)
	}
	t.Cleanup(func() { _ = rawTx.Rollback() })

	base, err := gorm.Open(scopeDialector{}, &gorm.Config{SkipDefaultTransaction: true})
	if err != nil {
		t.Fatalf("构造空转 gorm 句柄失败: %v", err)
	}
	conn := base.Session(&gorm.Session{})
	conn.Statement.DB = conn
	conn.Statement.ConnPool = rawTx
	return conn
}

// ===== 同工程复用 =====

func TestInProjectScopeReusesSameProjectTx(t *testing.T) {
	db := newScopeDB(t)

	var (
		outerTx, innerTx *gorm.DB
		outerPID         string
		innerRan         bool
	)

	err := InProjectScope(context.Background(), db, pidA, func(tx *gorm.DB) error {
		outerTx = tx
		_, pid, pidOK := txctx.Active(tx.Statement.Context)
		if !pidOK {
			t.Fatal("外层事务应把句柄挂到 ctx")
		}
		outerPID = pid

		return InProjectScope(tx.Statement.Context, db, pidA, func(itx *gorm.DB) error {
			innerTx = itx
			innerRan = true
			return nil
		})
	})
	if err != nil {
		t.Fatalf("同工程嵌套应成功: %v", err)
	}
	if outerPID != pidA {
		t.Fatalf("ctx 里的 projectID 应为 %q，实际 %q", pidA, outerPID)
	}
	if !innerRan {
		t.Fatal("内层回调应执行")
	}
	if innerTx == nil || innerTx.Statement.ConnPool != outerTx.Statement.ConnPool {
		t.Fatal("同工程嵌套必须复用外层事务连接")
	}
}

func TestInProjectScopeTxReusesSameProjectTx(t *testing.T) {
	db := newScopeDB(t)

	got, err := InProjectScopeTx(context.Background(), db, pidA, func(tx *gorm.DB) (string, error) {
		return InProjectScopeTx(tx.Statement.Context, db, pidA, func(inner *gorm.DB) (string, error) {
			if inner.Statement.ConnPool != tx.Statement.ConnPool {
				return "", errors.New("内层没有复用外层事务连接")
			}
			return "inner-value", nil
		})
	})
	if err != nil {
		t.Fatalf("同工程嵌套应成功: %v", err)
	}
	if got != "inner-value" {
		t.Fatalf("应带回内层结果，实际 %q", got)
	}
}

// ===== 跨工程硬失败 =====

func TestInProjectScopeRejectsCrossProjectNesting(t *testing.T) {
	db := newScopeDB(t)

	var innerErr = errors.New("内层不应执行")
	err := InProjectScope(context.Background(), db, pidA, func(tx *gorm.DB) error {
		ferr := InProjectScope(tx.Statement.Context, db, pidB, func(*gorm.DB) error {
			return innerErr
		})
		if !errors.Is(ferr, ErrProjectScopeMismatch) {
			t.Fatalf("跨工程嵌套应返回 ErrProjectScopeMismatch，实际 %v", ferr)
		}
		if errors.Is(ferr, innerErr) {
			t.Fatal("跨工程嵌套不得进入内层回调")
		}
		return nil
	})
	if err != nil {
		t.Fatalf("外层应正常结束: %v", err)
	}
}

func TestInProjectScopeTxRejectsCrossProjectNesting(t *testing.T) {
	db := newScopeDB(t)

	_, err := InProjectScopeTx(context.Background(), db, pidA, func(tx *gorm.DB) (string, error) {
		_, ferr := InProjectScopeTx[string](tx.Statement.Context, db, pidB, func(*gorm.DB) (string, error) {
			return "leaked", nil
		})
		if !errors.Is(ferr, ErrProjectScopeMismatch) {
			return "", fmt.Errorf("跨工程嵌套应返回 ErrProjectScopeMismatch，实际 %v", ferr)
		}
		// 外层继续：跨工程失败不应污染外层事务。
		return "outer-ok", nil
	})
	if err != nil {
		t.Fatalf("外层应成功: %v", err)
	}
}

// 跨工程嵌套的返回值必须是零值，不得带回半截数据。
func TestInProjectScopeTxCrossProjectReturnsZero(t *testing.T) {
	db := newScopeDB(t)

	got, err := InProjectScopeTx[string](context.Background(), db, pidA, func(tx *gorm.DB) (string, error) {
		return "", InProjectScope(tx.Statement.Context, db, pidB, func(*gorm.DB) error { return nil })
	})
	if !errors.Is(err, ErrProjectScopeMismatch) {
		t.Fatalf("应返回 ErrProjectScopeMismatch，实际 %v", err)
	}
	if got != "" {
		t.Fatalf("失败时应返回零值，实际 %q", got)
	}
}

// 未绑定 projectID 的外层事务（普通 WithTxCtx）不拦截任何工程。
func TestInProjectScopeAllowsAnyProjectWhenOuterPidEmpty(t *testing.T) {
	db := newScopeDB(t)

	err := InProjectScope(context.Background(), db, pidA, func(tx *gorm.DB) error {
		// 手工构造一个「有事务但未绑定工程」的 ctx。
		plain := txctx.With(context.Background(), tx, "")
		return InProjectScope(plain, db, pidB, func(*gorm.DB) error { return nil })
	})
	if err != nil {
		t.Fatalf("外层未绑定工程时不应判为冲突: %v", err)
	}
}

// ===== 与 AfterCommit 的联调 =====

func TestInProjectScopeRunsAfterCommitOnSuccess(t *testing.T) {
	db := newScopeDB(t)

	var hits atomic.Int32
	serr := InProjectScope(context.Background(), db, pidA, func(tx *gorm.DB) error {
		if !task.InTxScope(tx.Statement.Context) {
			t.Error("回调内应处于提交后作用域")
		}
		if !task.AfterCommit(tx.Statement.Context, func() { hits.Add(1) }) {
			t.Error("回调内应能登记 AfterCommit")
		}
		if hits.Load() != 0 {
			t.Error("提交前不得执行")
		}
		return nil
	})
	if serr != nil {
		t.Fatalf("InProjectScope 应成功: %v", serr)
	}
	if hits.Load() != 1 {
		t.Fatalf("提交后应触发 1 次，实际 %d", hits.Load())
	}
}

func TestInProjectScopeDiscardsAfterCommitOnFailure(t *testing.T) {
	db := newScopeDB(t)
	boom := errors.New("业务失败")

	var hits atomic.Int32
	err := InProjectScope(context.Background(), db, pidA, func(tx *gorm.DB) error {
		task.AfterCommit(tx.Statement.Context, func() { hits.Add(1) })
		return boom
	})
	if !errors.Is(err, boom) {
		t.Fatalf("应原样返回业务错误，实际 %v", err)
	}
	if hits.Load() != 0 {
		t.Fatalf("回滚后不得触发，实际 %d", hits.Load())
	}
}

// 嵌套同工程：两个回调都只在最外层提交后各触发一次。
func TestInProjectScopeNestedFiresOnceOnOuterCommit(t *testing.T) {
	db := newScopeDB(t)

	var hits atomic.Int32
	err := InProjectScope(context.Background(), db, pidA, func(tx *gorm.DB) error {
		task.AfterCommit(tx.Statement.Context, func() { hits.Add(1) })
		return InProjectScope(tx.Statement.Context, db, pidA, func(inner *gorm.DB) error {
			task.AfterCommit(inner.Statement.Context, func() { hits.Add(1) })
			if hits.Load() != 0 {
				t.Error("提交前不得执行")
			}
			return nil
		})
	})
	if err != nil {
		t.Fatalf("嵌套应成功: %v", err)
	}
	if hits.Load() != 2 {
		t.Fatalf("两个回调应各触发一次，实际 %d", hits.Load())
	}
}

// Runner.Go 在工程作用域事务内投递：提交后才执行，回滚则永不执行。
func TestInProjectScopeBackgroundRespectsCommit(t *testing.T) {
	db := newScopeDB(t)

	var committed, rolledBack atomic.Int32
	runner := task.NewRunner(task.RunnerOptions{OnError: func(err error) { t.Errorf("不应有错误: %v", err) }})

	if err := InProjectScope(context.Background(), db, pidA, func(tx *gorm.DB) error {
		runner.Go(tx.Statement.Context, func(context.Context) error {
			committed.Add(1)
			return nil
		})
		return nil
	}); err != nil {
		t.Fatalf("提交路径应成功: %v", err)
	}
	if err := runner.Wait(context.Background()); err != nil {
		t.Fatalf("排空失败: %v", err)
	}
	if committed.Load() != 1 {
		t.Fatalf("提交后应执行 1 次，实际 %d", committed.Load())
	}

	boom := errors.New("回滚")
	if err := InProjectScope(context.Background(), db, pidA, func(tx *gorm.DB) error {
		runner.Go(tx.Statement.Context, func(context.Context) error {
			rolledBack.Add(1)
			return nil
		})
		return boom
	}); !errors.Is(err, boom) {
		t.Fatalf("应返回业务错误，实际 %v", err)
	}
	if rolledBack.Load() != 0 {
		t.Fatalf("回滚后不得执行，实际 %d", rolledBack.Load())
	}
}

// ErrProjectScopeMismatch 是稳定的哨兵错误，文案不得泄露实现细节。
func TestErrProjectScopeMismatchIsSentinel(t *testing.T) {
	if ErrProjectScopeMismatch == nil {
		t.Fatal("ErrProjectScopeMismatch 不应为 nil")
	}
	if !errors.Is(ErrProjectScopeMismatch, ErrProjectScopeMismatch) {
		t.Fatal("应可作为哨兵错误匹配")
	}
	if ErrProjectScopeMismatch.Error() == "" {
		t.Fatal("错误文案不应为空")
	}
}
