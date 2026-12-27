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

type optionTxPool struct {
	failingTxPool
	options *sql.TxOptions
}

func (p *optionTxPool) BeginTx(_ context.Context, opts *sql.TxOptions) (*sql.Tx, error) {
	if opts != nil {
		copied := *opts
		p.options = &copied
	}
	return nil, p.err
}

func TestWithTxPassesIsolationAndReadOnlyOptions(t *testing.T) {
	beginErr := errors.New("controlled begin failure")
	pool := &optionTxPool{failingTxPool: failingTxPool{err: beginErr}}
	db, err := gorm.Open(stubDialector{name: "mysql"}, &gorm.Config{ConnPool: pool})
	if err != nil {
		t.Fatal(err)
	}
	opts := &sql.TxOptions{Isolation: sql.LevelRepeatableRead, ReadOnly: true}
	if _, err := WithTx(context.Background(), db, func(*gorm.DB) (int, error) { t.Fatal("Begin失败不应执行回调"); return 1, nil }, opts); !errors.Is(err, beginErr) {
		t.Fatalf("错误未原样传回: %v", err)
	}
	if pool.options == nil || *pool.options != *opts {
		t.Fatalf("事务选项未传给驱动: %+v", pool.options)
	}
}

func TestWithTxRejectsOptionsInsideUnknownOuterTransaction(t *testing.T) {
	db, err := gorm.Open(stubDialector{name: "mysql"}, &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	ctx := WithTxCtx(context.Background(), db, "")
	if _, err := WithTx(ctx, db, func(*gorm.DB) (int, error) {
		t.Fatal("不能在未知外层隔离级别内伪造新快照")
		return 1, nil
	}, &sql.TxOptions{Isolation: sql.LevelRepeatableRead, ReadOnly: true}); !errors.Is(err, ErrTxNestedOptions) {
		t.Fatalf("未拒绝重设事务选项: %v", err)
	}
}

type transactionHandlePool struct{ failingTxPool }

func (transactionHandlePool) Commit() error   { return nil }
func (transactionHandlePool) Rollback() error { return nil }

func TestWithTxRejectsOptionsOnTransactionHandleWithPlainContext(t *testing.T) {
	db, err := gorm.Open(stubDialector{name: "mysql"}, &gorm.Config{ConnPool: transactionHandlePool{}})
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	if _, _, active := ActiveTx(ctx); active {
		t.Fatal("夹具必须使用没有 WithTxCtx 的普通上下文")
	}
	got, err := WithTx(ctx, db, func(*gorm.DB) (int, error) {
		t.Fatal("事务句柄不能通过 savepoint 忽略新隔离选项")
		return 1, nil
	}, &sql.TxOptions{Isolation: sql.LevelRepeatableRead, ReadOnly: true})
	if !errors.Is(err, ErrTxNestedOptions) || got != 0 {
		t.Fatalf("未拒绝事务句柄重设选项：value=%d err=%v", got, err)
	}
}
