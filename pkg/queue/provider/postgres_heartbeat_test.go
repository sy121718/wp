package queueprovider

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"fmt"
	"sync/atomic"
	"testing"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/callbacks"
	"gorm.io/gorm/clause"
	"gorm.io/gorm/schema"
)

var hbStubSeq atomic.Int64

type hbStubDialector struct{}

func (hbStubDialector) Name() string { return "hbstub" }
func (hbStubDialector) Initialize(db *gorm.DB) error {
	callbacks.RegisterDefaultCallbacks(db, &callbacks.Config{})
	return nil
}
func (hbStubDialector) Migrator(*gorm.DB) gorm.Migrator                { return nil }
func (hbStubDialector) DataTypeOf(*schema.Field) string                { return "" }
func (hbStubDialector) DefaultValueOf(*schema.Field) clause.Expression { return nil }
func (hbStubDialector) BindVarTo(w clause.Writer, _ *gorm.Statement, _ any) {
	_ = w.WriteByte('?')
}
func (hbStubDialector) QuoteTo(w clause.Writer, s string) { _, _ = w.WriteString(s) }
func (hbStubDialector) Explain(string, ...any) string     { return "" }
func (hbStubDialector) SavePoint(*gorm.DB, string) error  { return nil }
func (hbStubDialector) RollbackTo(*gorm.DB, string) error { return nil }

type hbStubDriver struct {
	exec func(context.Context) (driver.Result, error)
}

func (d hbStubDriver) Open(string) (driver.Conn, error) { return hbStubConn{exec: d.exec}, nil }

type hbStubConn struct {
	exec func(context.Context) (driver.Result, error)
}

func (c hbStubConn) Prepare(string) (driver.Stmt, error) { return hbStubStmt{exec: c.exec}, nil }
func (hbStubConn) Close() error                          { return nil }
func (hbStubConn) Begin() (driver.Tx, error)             { return nil, errors.New("unused") }

type hbStubStmt struct {
	exec func(context.Context) (driver.Result, error)
}

func (hbStubStmt) Close() error  { return nil }
func (hbStubStmt) NumInput() int { return -1 }
func (s hbStubStmt) Exec([]driver.Value) (driver.Result, error) {
	return s.exec(context.Background())
}
func (s hbStubStmt) ExecContext(ctx context.Context, _ []driver.NamedValue) (driver.Result, error) {
	return s.exec(ctx)
}
func (hbStubStmt) Query([]driver.Value) (driver.Rows, error) { return nil, errors.New("unused") }

func newHBStubDB(t *testing.T, fn func(context.Context) (driver.Result, error)) *gorm.DB {
	t.Helper()
	name := fmt.Sprintf("hbstub%d", hbStubSeq.Add(1))
	sql.Register(name, hbStubDriver{exec: fn})
	sqlDB, err := sql.Open(name, "")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = sqlDB.Close() })
	db, err := gorm.Open(hbStubDialector{}, &gorm.Config{
		ConnPool:               sqlDB,
		SkipDefaultTransaction: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	return db
}

func TestHeartbeatSurvivesTransientDBErrorAndStopsOnLeaseLost(t *testing.T) {
	var calls atomic.Int64
	recovered := make(chan struct{}, 1)
	done := make(chan struct{})

	db := newHBStubDB(t, func(context.Context) (driver.Result, error) {
		n := calls.Add(1)
		switch n {
		case 1:
			return nil, errors.New("transient network blip")
		case 2:
			select {
			case recovered <- struct{}{}:
			default:
			}
			return driver.RowsAffected(1), nil
		default:
			// 第三次模拟租约已被其他 worker 回收：RowsAffected=0，此时应停止续租。
			return driver.RowsAffected(0), nil
		}
	})

	p := NewPostgresProvider(db, WithPostgresLease(time.Second, 15*time.Millisecond))
	stop := make(chan struct{})
	defer func() {
		select {
		case <-stop:
		default:
			close(stop)
		}
	}()

	go func() {
		defer close(done)
		p.heartbeat(context.Background(), &claimedJob{ID: 7, Kind: "demo", LeaseEpoch: 1}, "w1", stop)
	}()

	select {
	case <-recovered:
	case <-time.After(2 * time.Second):
		t.Fatal("单次 DB 瞬时错误后 heartbeat 不得永久退出，必须继续续租")
	}

	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("RowsAffected=0（租约丢失）时 heartbeat 必须停止续租")
	}
	if got := calls.Load(); got != 3 {
		t.Fatalf("预期经历 1 次瞬时错误 + 1 次恢复 + 1 次租约丢失退出（共 3 次），实际 %d 次", got)
	}
}
