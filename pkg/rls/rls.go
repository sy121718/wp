package rls

import (
	"context"
	"database/sql"
	"errors"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"go_wp/pkg/database/txctx"
	"go_wp/pkg/task"
)

const SettingKey = "app.project_id"

var ErrInvalidProjectID = errors.New("rls: 工程 id 不是合法 uuid")

var ErrNotInTransaction = errors.New("rls: 会话变量必须在事务内设置（事务外会立即失效）")

// ErrProjectScopeMismatch 表示嵌套事务内请求了与外层不一致的工程作用域。
//
// 直接复用外层事务会把 A 工程的数据写进 B 工程的作用域，因此这里必须硬失败，
// 不允许「静默复用」或「另开一条连接悄悄换 scope」。
var ErrProjectScopeMismatch = errors.New("rls: 嵌套事务工程作用域与外层不一致")

func ScopeTx(tx *gorm.DB, projectID string) error {
	if tx == nil || tx.Statement == nil {
		return ErrNotInTransaction
	}

	if _, ok := txctx.TransactionPool(tx).(*sql.Tx); !ok {
		return ErrNotInTransaction
	}
	if _, err := uuid.Parse(projectID); err != nil {
		return ErrInvalidProjectID
	}
	return tx.Exec("SELECT set_config('"+SettingKey+"', ?, true)", projectID).Error
}

func BypassedRole(ctx context.Context, db *gorm.DB) (bool, error) {

	identity, err := ProbeIdentity(ctx, db)
	if err != nil {
		return false, err
	}
	return identity.BypassesRLS(), nil
}

// InProjectScope 在绑定了工程作用域的事务里执行回调。
//
// 三种入口状态：
//   - ctx 已在事务中且 projectID 与外层一致：直接复用外层事务（保持同一个 AfterCommit 作用域，
//     不重复触发提交后回调，也不重复设置会话变量）；
//   - ctx 已在事务中但 projectID 与外层不同：返回 ErrProjectScopeMismatch，绝不跨工程复用；
//   - ctx 已在事务中但外层未绑定工程（projectID 为空，如 database.WithTx 开的普通事务）：
//     在同一外层事务内补设 RLS 会话变量后复用，绝不静默跳过作用域设置；
//   - ctx 不在事务中：新开事务，设 RLS 会话变量后执行 fn。
//
// 事务内把 tx 与 projectID 绑到传给 fn 的 tx.Statement.Context，因此 fn 内部用
// database.DB(ctx, ...) / database.Query[T](ctx, ...) 会自动加入本事务。
func InProjectScope(ctx context.Context, db *gorm.DB, projectID string, fn func(tx *gorm.DB) error) error {
	_, err := InProjectScopeTx(ctx, db, projectID, func(tx *gorm.DB) (struct{}, error) {
		return struct{}{}, fn(tx)
	})
	return err
}

var (
	ErrTxDBNil   = errors.New("rls: 工程作用域事务必须给出数据库句柄")
	ErrTxFuncNil = errors.New("rls: 工程作用域事务必须给出回调")
)

// InProjectScopeTx 是 InProjectScope 的带返回值版本：事务内产生的结果直接带回。
//
// 事务边界识别按函数名后缀 Tx 匹配（public/test/architecture/tx_boundary_scan_test.go），
// 因此该入口必须以 Tx 结尾命名。失败时返回结果类型的零值，不交回半截数据。
//
// 提交后回调与嵌套复用的接入点全部在这里（InProjectScope 也走这里），单点接入、零重复触发。
func InProjectScopeTx[R any](ctx context.Context, db *gorm.DB, projectID string, fn func(tx *gorm.DB) (R, error)) (R, error) {
	var zero R
	if _, err := uuid.Parse(projectID); err != nil {
		return zero, ErrInvalidProjectID
	}
	if db == nil {
		return zero, ErrTxDBNil
	}
	if fn == nil {
		return zero, ErrTxFuncNil
	}
	ctx = txctx.Context(ctx, db)
	if err := txctx.EnsureActive(ctx); err != nil {
		return zero, err
	}

	// 外层已有活跃事务：同工程复用，异工程硬失败，外层未绑定工程作用域时补设后复用。
	if activeTx, activePID, inTx := txctx.Active(ctx); inTx {
		if activePID != "" && activePID != projectID {
			return zero, ErrProjectScopeMismatch
		}
		if activePID == "" {
			// 外层是普通事务（database.WithTx 绑定 projectID=""）：事务里从来没有执行过
			// set_config，RLS 谓词的 current_setting('app.project_id', true) 为 NULL 会
			// fail-closed 把全部行判为不匹配。静默跳过作用域设置同样不可接受，必须在本事务内
			// 先设作用域再交给 fn，并回写到外层事务共享的 scopeSlot，防止后续嵌套调用静默
			// 切换到另一工程（AGENTS.md 不变量：禁止跨工程复用事务）。
			// set_config(..., true) 是事务本地，提交即失效，不污染连接。
			if serr := ScopeTx(activeTx, projectID); serr != nil {
				return zero, serr
			}
			if !txctx.BindProject(ctx, projectID) {
				return zero, ErrProjectScopeMismatch
			}
			scoped := txctx.With(ctx, activeTx, projectID)
			out, err := fn(activeTx.WithContext(scoped))
			if err != nil {
				return zero, err
			}
			return out, nil
		}
		out, err := fn(activeTx.WithContext(ctx))
		if err != nil {
			return zero, err
		}
		return out, nil
	}

	txCtx, hook, isOuter := task.EnterTxScope(ctx)

	var out R
	err := db.WithContext(txCtx).Transaction(func(tx *gorm.DB) error {
		scopedCtx := txctx.With(txCtx, tx, "")
		defer txctx.Close(scopedCtx)
		if serr := ScopeTx(tx, projectID); serr != nil {
			return serr
		}
		if !txctx.BindProject(scopedCtx, projectID) {
			return ErrProjectScopeMismatch
		}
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
