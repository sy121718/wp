package navigationservice

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"fmt"
	"io"
	"sync/atomic"
	"testing"

	"gorm.io/gorm"
	"gorm.io/gorm/callbacks"
	"gorm.io/gorm/clause"
	"gorm.io/gorm/schema"
)

// txRunnerStub 记录事务开启与提交次数，并把事务体交给预置句柄。
type txRunnerStub struct {
	calls    int
	commits  int
	tx       *gorm.DB
	err      error
	txBodyFn func(tx *gorm.DB) error
}

func (s *txRunnerStub) Transaction(ctx context.Context, fn func(tx *gorm.DB) error) error {
	s.calls++
	if s.err != nil {
		return s.err
	}
	if err := fn(s.tx); err != nil {
		return err
	}
	s.commits++
	return nil
}

// newScopeOnlyTx 构造只承载 SET LOCAL 语句的空转事务句柄，不需要真实数据库。
func newScopeOnlyTx(t *testing.T) *gorm.DB {
	t.Helper()

	db, err := sql.Open(driverStubDriverName(t), "")
	if err != nil {
		t.Fatalf("打开空转连接失败: %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })
	tx, err := db.Begin()
	if err != nil {
		t.Fatalf("开启空转事务失败: %v", err)
	}
	t.Cleanup(func() { _ = tx.Rollback() })

	base, oerr := gorm.Open(driverStubDialector{}, &gorm.Config{SkipDefaultTransaction: true})
	if oerr != nil {
		t.Fatalf("构造空转 gorm 句柄失败: %v", oerr)
	}

	conn := base.Session(&gorm.Session{})
	conn.Statement.DB = conn
	conn.Statement.ConnPool = tx
	return conn
}

var driverStubSeq atomic.Int64

func driverStubDriverName(t *testing.T) string {
	t.Helper()
	name := fmt.Sprintf("navigationwritestub%d", driverStubSeq.Add(1))
	sql.Register(name, driverStubDriver{})
	return name
}

type driverStubDriver struct{}

type driverStubDialector struct{}

func (driverStubDialector) Name() string { return "navigationwritestub" }

func (driverStubDialector) Initialize(db *gorm.DB) error {
	callbacks.RegisterDefaultCallbacks(db, &callbacks.Config{})
	return nil
}
func (driverStubDialector) Migrator(*gorm.DB) gorm.Migrator                { return nil }
func (driverStubDialector) DataTypeOf(*schema.Field) string                { return "" }
func (driverStubDialector) DefaultValueOf(*schema.Field) clause.Expression { return nil }
func (driverStubDialector) BindVarTo(writer clause.Writer, _ *gorm.Statement, _ any) {
	_ = writer.WriteByte('?')
}
func (driverStubDialector) QuoteTo(writer clause.Writer, str string) {
	_, _ = writer.WriteString(str)
}
func (driverStubDialector) Explain(string, ...any) string     { return "" }
func (driverStubDialector) SavePoint(*gorm.DB, string) error  { return nil }
func (driverStubDialector) RollbackTo(*gorm.DB, string) error { return nil }

func (driverStubDriver) Open(string) (driver.Conn, error) { return driverStubConn{}, nil }

type driverStubConn struct{}

type driverStubTx struct{ *driverStubConn }

func (driverStubConn) Prepare(string) (driver.Stmt, error) { return driverStubStmt{}, nil }
func (driverStubConn) Close() error                        { return nil }
func (driverStubConn) Begin() (driver.Tx, error)           { return driverStubTx{&driverStubConn{}}, nil }
func (c driverStubConn) BeginTx(context.Context, driver.TxOptions) (driver.Tx, error) {
	return driverStubTx{&c}, nil
}
func (driverStubConn) Ping(context.Context) error { return nil }
func (driverStubTx) Commit() error                { return nil }
func (driverStubTx) Rollback() error              { return nil }

type driverStubStmt struct{}

func (driverStubStmt) Close() error  { return nil }
func (driverStubStmt) NumInput() int { return -1 }
func (driverStubStmt) Exec([]driver.Value) (driver.Result, error) {
	return driver.RowsAffected(1), nil
}
func (driverStubStmt) Query([]driver.Value) (driver.Rows, error) { return driverStubRows{}, nil }

type driverStubRows struct{}

func (driverStubRows) Columns() []string              { return []string{"set_config"} }
func (driverStubRows) Close() error                   { return nil }
func (driverStubRows) Next(dest []driver.Value) error { return io.EOF }
