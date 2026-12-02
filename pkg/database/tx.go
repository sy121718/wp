package database

import (
	"context"
	"errors"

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
func WithTx[R any](ctx context.Context, db *gorm.DB, fn func(tx *gorm.DB) (R, error)) (R, error) {
	var zero R
	if db == nil {
		return zero, ErrTxDBNil
	}
	if fn == nil {
		return zero, ErrTxFuncNil
	}
	var out R
	err := db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		value, ferr := fn(tx)
		if ferr != nil {
			return ferr
		}
		out = value
		return nil
	})
	if err != nil {
		return zero, err
	}
	return out, nil
}
