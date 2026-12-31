package rls

import (
	"context"
	"database/sql"
	"errors"
	"strconv"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"go_wp/pkg/database/txctx"
	"go_wp/pkg/task"
)

const (
	SubjectSettingKey    = "app.subject_id"
	ActorSettingKey      = "app.actor_id"
	SiteSettingKey       = "app.site_id"
	GovernanceSettingKey = "app.subject_governance"
)

var (
	ErrInvalidSubjectID     = errors.New("rls: 主体 id 不是合法非零 uuid")
	ErrInvalidActorID       = errors.New("rls: 操作人 id 必须大于零")
	ErrSubjectScopeMismatch = errors.New("rls: 嵌套事务主体或操作人与外层不一致")
	ErrInvalidSiteID        = errors.New("rls: 站点 id 不是合法非零 uuid")
	ErrSiteScopeMismatch    = errors.New("rls: 嵌套事务站点与外层不一致")
)

func validScopeID(id string) bool {
	parsed, err := uuid.Parse(id)
	return err == nil && parsed != uuid.Nil
}

// InSubjectScopeTx 仅承载可信调用层已校验的主体与操作人范围，不证明身份或授权。
// 纯主体事务不绑定工程；补设工程仍须经过原 InProjectScopeTx 的单工程限制。
func InSubjectScopeTx[R any](ctx context.Context, db *gorm.DB, subjectID string, actorID uint64, fn func(*gorm.DB) (R, error)) (R, error) {
	var zero R
	if !validScopeID(subjectID) {
		return zero, ErrInvalidSubjectID
	}
	if actorID == 0 {
		return zero, ErrInvalidActorID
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
	if active, _, ok := txctx.Active(ctx); ok {
		if err := bindSubject(active, ctx, subjectID, actorID); err != nil {
			return zero, err
		}
		out, err := fn(active.WithContext(ctx))
		if err != nil {
			return zero, err
		}
		return out, nil
	}

	// 未经统一事务入口建立的裸事务没有提交回调所有者，拒绝冒充最外层提交。
	if db.Statement != nil {
		if _, ok := db.Statement.ConnPool.(gorm.TxCommitter); ok {
			return zero, ErrNotInTransaction
		}
	}
	txCtx, hook, isOuter := task.EnterTxScope(ctx)
	var out R
	err := db.WithContext(txCtx).Transaction(func(tx *gorm.DB) error {
		scoped := txctx.With(txCtx, tx, "")
		defer txctx.Close(scoped)
		if err := bindSubject(tx, scoped, subjectID, actorID); err != nil {
			return err
		}
		value, err := fn(tx.WithContext(scoped))
		if err != nil {
			return err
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

func bindSubject(tx *gorm.DB, ctx context.Context, subjectID string, actorID uint64) error {
	current, actor, _, ok := txctx.ActiveSubject(ctx)
	if actor != 0 && actor != actorID {
		return ErrSubjectScopeMismatch
	}
	if ok {
		if current != subjectID || actor != actorID {
			return ErrSubjectScopeMismatch
		}
		return nil
	}
	if tx == nil || tx.Statement == nil {
		return ErrNotInTransaction
	}
	if _, ok := txctx.TransactionPool(tx).(*sql.Tx); !ok {
		return ErrNotInTransaction
	}
	if err := tx.Exec("SELECT set_config(?, ?, true), set_config(?, ?, true)", SubjectSettingKey, subjectID, ActorSettingKey, strconv.FormatUint(actorID, 10)).Error; err != nil {
		return err
	}
	if !txctx.BindSubject(ctx, subjectID, actorID) {
		return ErrSubjectScopeMismatch
	}
	return nil
}

// ScopeSiteTx 在主体事务中补设受信调用层已校验的站点范围，不核验站点归属或权限。
// 已绑定站点不能切换；设置只对当前事务生效。
func ScopeSiteTx(tx *gorm.DB, siteID string) error {
	if !validScopeID(siteID) {
		return ErrInvalidSiteID
	}
	if tx == nil || tx.Statement == nil {
		return ErrNotInTransaction
	}
	if _, ok := txctx.TransactionPool(tx).(*sql.Tx); !ok {
		return ErrNotInTransaction
	}
	ctx := txctx.Context(tx.Statement.Context, tx)
	if err := txctx.Match(ctx, tx); err != nil {
		return err
	}
	if err := txctx.EnsureActive(ctx); err != nil {
		return err
	}
	_, _, site, ok := txctx.ActiveSubject(ctx)
	if !ok {
		return ErrNotInTransaction
	}
	if site != "" {
		if site != siteID {
			return ErrSiteScopeMismatch
		}
		return nil
	}
	if err := tx.Exec("SELECT set_config(?, ?, true)", SiteSettingKey, siteID).Error; err != nil {
		return err
	}
	if !txctx.BindSite(ctx, siteID) {
		return ErrSiteScopeMismatch
	}
	return nil
}

// ScopeGovernanceTx 仅承载事务内治理标志，不证明超管权限。
// 调用方必须先执行 RequireActiveSuperAdminTx；操作人只取当前事务已绑定的槽。
func ScopeGovernanceTx(tx *gorm.DB) error {
	if tx == nil || tx.Statement == nil {
		return ErrNotInTransaction
	}
	if _, ok := txctx.TransactionPool(tx).(*sql.Tx); !ok {
		return ErrNotInTransaction
	}
	ctx := txctx.Context(tx.Statement.Context, tx)
	if err := txctx.Match(ctx, tx); err != nil {
		return err
	}
	if err := txctx.EnsureActive(ctx); err != nil {
		return err
	}
	_, actorID, _, ok := txctx.ActiveSubject(ctx)
	if !ok || actorID == 0 {
		return ErrNotInTransaction
	}
	return tx.Exec("SELECT set_config(?, ?, true)", GovernanceSettingKey, strconv.FormatUint(actorID, 10)).Error
}

// ScopeGovernanceDirectoryTx 只为全局主体目录设置事务本地治理范围，不绑定主体。
// 调用前必须执行 Admin.RequireActiveSuperAdminTx；本函数不证明超管，也不授予其他表权限。
func ScopeGovernanceDirectoryTx(tx *gorm.DB, actorID uint64) error {
	if actorID == 0 {
		return ErrInvalidActorID
	}
	if tx == nil || tx.Statement == nil {
		return ErrNotInTransaction
	}
	if _, ok := txctx.TransactionPool(tx).(*sql.Tx); !ok {
		return ErrNotInTransaction
	}
	ctx := txctx.Context(tx.Statement.Context, tx)
	if err := txctx.Match(ctx, tx); err != nil {
		return err
	}
	if err := txctx.EnsureActive(ctx); err != nil {
		return err
	}
	if !txctx.InTx(ctx) {
		return ErrNotInTransaction
	}
	_, currentActor, _, _ := txctx.ActiveSubject(ctx)
	if currentActor != 0 && currentActor != actorID {
		return ErrSubjectScopeMismatch
	}
	actor := strconv.FormatUint(actorID, 10)
	if err := tx.Exec("SELECT set_config(?, ?, true), set_config(?, ?, true)", ActorSettingKey, actor, GovernanceSettingKey, actor).Error; err != nil {
		return err
	}
	if !txctx.BindActor(ctx, actorID) {
		return ErrSubjectScopeMismatch
	}
	return nil
}
