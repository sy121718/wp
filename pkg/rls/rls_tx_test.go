package rls

import (
	"context"
	"database/sql"
	"errors"
	"testing"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
	"gorm.io/gorm/schema"
)

type stubDialector struct{}

func (stubDialector) Name() string                                   { return "mysql" }
func (stubDialector) Initialize(*gorm.DB) error                      { return nil }
func (stubDialector) Migrator(*gorm.DB) gorm.Migrator                { return nil }
func (stubDialector) DataTypeOf(*schema.Field) string                { return "" }
func (stubDialector) DefaultValueOf(*schema.Field) clause.Expression { return clause.Expr{} }
func (stubDialector) BindVarTo(clause.Writer, *gorm.Statement, any)  {}
func (stubDialector) QuoteTo(clause.Writer, string)                  {}
func (stubDialector) Explain(string, ...any) string                  { return "" }

type failingTxPool struct{ err error }

func (p failingTxPool) PrepareContext(context.Context, string) (*sql.Stmt, error) {
	return nil, p.err
}
func (p failingTxPool) ExecContext(context.Context, string, ...interface{}) (sql.Result, error) {
	return nil, p.err
}
func (p failingTxPool) QueryContext(context.Context, string, ...interface{}) (*sql.Rows, error) {
	return nil, p.err
}
func (p failingTxPool) QueryRowContext(context.Context, string, ...interface{}) *sql.Row {
	return &sql.Row{}
}
func (p failingTxPool) BeginTx(context.Context, *sql.TxOptions) (*sql.Tx, error) {
	return nil, p.err
}

func TestInProjectScopeTxValidatesProjectIDBeforeTouchingDB(t *testing.T) {
	called := false
	got, err := InProjectScopeTx(context.Background(), nil, "not-a-uuid", func(*gorm.DB) (int, error) {
		called = true
		return 1, nil
	})
	if !errors.Is(err, ErrInvalidProjectID) {
		t.Fatalf("非法工程 id 应报 ErrInvalidProjectID，实际 %v", err)
	}
	if got != 0 || called {
		t.Fatalf("校验失败不应进入回调：got=%d called=%v", got, called)
	}
}

func TestInProjectScopeTxGuardsNilArguments(t *testing.T) {
	if _, err := InProjectScopeTx(context.Background(), nil, "6f8b1b0e-0000-4000-8000-000000000000", func(*gorm.DB) (int, error) { return 0, nil }); !errors.Is(err, ErrTxDBNil) {
		t.Fatalf("nil 数据库句柄应报 ErrTxDBNil，实际 %v", err)
	}
	db, err := gorm.Open(stubDialector{}, &gorm.Config{})
	if err != nil {
		t.Fatalf("构造 stub 方言失败: %v", err)
	}
	if _, err := InProjectScopeTx[int](context.Background(), db, "6f8b1b0e-0000-4000-8000-000000000000", nil); !errors.Is(err, ErrTxFuncNil) {
		t.Fatalf("nil 回调应报 ErrTxFuncNil，实际 %v", err)
	}
}

func TestInProjectScopeTxReturnsZeroOnBeginFailure(t *testing.T) {
	beginErr := errors.New("begin failed")
	db, err := gorm.Open(stubDialector{}, &gorm.Config{ConnPool: failingTxPool{err: beginErr}})
	if err != nil {
		t.Fatalf("构造 stub 方言失败: %v", err)
	}
	got, err := InProjectScopeTx(context.Background(), db, "6f8b1b0e-0000-4000-8000-000000000000", func(*gorm.DB) (string, error) {
		return "half", nil
	})
	if !errors.Is(err, beginErr) {
		t.Fatalf("事务开启失败应原样返回，实际 %v", err)
	}
	if got != "" {
		t.Fatalf("失败时不得交回半截结果，实际 %q", got)
	}
}
