package database

import (
	"context"
	"database/sql"
	"errors"
	"testing"

	"gorm.io/gorm"
)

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

func TestWithTxGuardsNilArguments(t *testing.T) {
	if _, err := WithTx(context.Background(), nil, func(*gorm.DB) (int, error) { return 0, nil }); !errors.Is(err, ErrTxDBNil) {
		t.Fatalf("nil 数据库句柄应报 ErrTxDBNil，实际 %v", err)
	}
	db, err := gorm.Open(stubDialector{name: "mysql"}, &gorm.Config{})
	if err != nil {
		t.Fatalf("构造 stub 方言失败: %v", err)
	}
	if _, err := WithTx[int](context.Background(), db, nil); !errors.Is(err, ErrTxFuncNil) {
		t.Fatalf("nil 回调应报 ErrTxFuncNil，实际 %v", err)
	}
}

func TestWithTxReturnsZeroOnBeginFailure(t *testing.T) {
	beginErr := errors.New("begin failed")
	db, err := gorm.Open(stubDialector{name: "mysql"}, &gorm.Config{ConnPool: failingTxPool{err: beginErr}})
	if err != nil {
		t.Fatalf("构造 stub 方言失败: %v", err)
	}
	called := false
	got, err := WithTx(context.Background(), db, func(tx *gorm.DB) (string, error) {
		called = true
		return "half", nil
	})
	if !errors.Is(err, beginErr) {
		t.Fatalf("事务开启失败应原样返回，实际 %v", err)
	}
	if got != "" {
		t.Fatalf("失败时不得交回半截结果，实际 %q", got)
	}
	if called {
		t.Fatal("事务未开启时不应执行回调")
	}
}
