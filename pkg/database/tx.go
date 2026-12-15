package database

import (
	"context"
	"errors"

	"go_wp/pkg/task"

	"gorm.io/gorm"
)

var (
	ErrTxDBNil   = errors.New("database: 事务必须给出数据库句柄")
	ErrTxFuncNil = errors.New("database: 事务必须给出回调")
)

// WithTx 在单个事务里执行回调，并把事务内产生的结果带回给调用方。
//
// 事务边界识别按函数名后缀 Tx 匹配（public/test/architecture/tx_boundary_scan_test.go），
// 因此该入口必须以 Tx 结尾命名。回调失败时事务回滚，并返回结果类型的零值 ——
// 不把回滚前赋过值的半截结果交给调用方。
//
// 与 task 的两处协作：
//   - 进入事务前用 task.EnterTxScope 建立（或复用外层的）提交后回调作用域；
//   - 事务内把 tx 与本作用域绑到传给 fn 的 tx.Statement.Context 上，因此 fn 内部既能
//     用 task.AfterCommit 登记提交后动作，也能用 DB(ctx, ...) / Query[T](ctx, ...)
//     自动加入本事务。
//
// 嵌套调用（外层已处于事务作用域）时 isOuter 为 false：只有最外层 COMMIT 才触发回调，
// 内层回滚不会提前丢弃外层登记的回调。
func WithTx[R any](ctx context.Context, db *gorm.DB, fn func(tx *gorm.DB) (R, error)) (R, error) {
	var zero R
	if db == nil {
		return zero, ErrTxDBNil
	}
	if fn == nil {
		return zero, ErrTxFuncNil
	}
	if activeTx, _, inTx := ActiveTx(ctx); inTx && activeTx != nil {
		return fn(activeTx.WithContext(ctx))
	}

	txCtx, hook, isOuter := task.EnterTxScope(ctx)

	var out R
	err := db.WithContext(txCtx).Transaction(func(tx *gorm.DB) error {
		scopedCtx := WithTxCtx(txCtx, tx, "")
		value, ferr := fn(tx.WithContext(scopedCtx))
		if ferr != nil {
			return ferr
		}
		out = value
		return nil
	})
	if err != nil {
		if isOuter {
			hook.Discard()
		}
		return zero, err
	}
	if isOuter {
		hook.RunCommitted(nil)
	}
	return out, nil
}
