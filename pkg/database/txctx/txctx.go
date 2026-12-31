// Package txctx 是事务上下文的中立承载层。
//
// 为什么单独成包：pkg/database 已经 import pkg/rls（rls_probe.go 用 rls.Identity 做
// 角色探针）。若让 pkg/rls 反过来 import pkg/database，两个包立刻形成 import 环。
// 把「ctx 里挂事务句柄 + projectID」这件最小的事放进只依赖 context / gorm 的子包，
// 双方都能引用，依赖图无环：
//
//	pkg/database → txctx；pkg/database → rls；pkg/rls → txctx；pkg/database → task；pkg/rls → task
//
// 本包是本仓基础设施的内部承载体，业务代码请用 pkg/database 的
// WithTxCtx / ActiveTx / InTx / DB / Query 五个入口，不要直接引用本包。
package txctx

import (
	"context"
	"database/sql"
	"errors"
	"sync"

	"gorm.io/gorm"
)

// scopeSlot 是同一事务生命周期内共享的工程作用域槽位。
//
// 外层普通事务（database.WithTx，初始 projectID=""）在回调内经 rls.InProjectScopeTx
// 补设 app.project_id 后，必须把绑定结果回写到同一个槽位：
// 否则外层后续再进 InProjectScopeTx(pidB) 时看到的仍是空串，会静默覆盖事务作用域并绕过
// ErrProjectScopeMismatch。
type scopeSlot struct {
	mu        sync.Mutex
	projectID string
	subjectID string
	actorID   uint64
	siteID    string
	closed    bool
}

var ErrTxClosed = errors.New("txctx: 事务作用域已经结束")

var ErrTxMismatch = errors.New("txctx: 上下文与事务连接不一致")

type scopedPool struct {
	gorm.ConnPool
	gorm.TxCommitter
	state *state
}

func (p *scopedPool) StmtContext(ctx context.Context, stmt *sql.Stmt) *sql.Stmt {
	return p.ConnPool.(gorm.Tx).StmtContext(ctx, stmt)
}

func (p *scopedPool) GetDBConn() (*sql.DB, error) {
	if connector, ok := p.ConnPool.(gorm.GetDBConnector); ok {
		return connector.GetDBConn()
	}
	return (&gorm.DB{Statement: &gorm.Statement{ConnPool: p.ConnPool}}).DB()
}

// TransactionPool 返回统一入口包装前的真实连接，供严格事务类型校验使用。
func TransactionPool(db *gorm.DB) gorm.ConnPool {
	if db == nil || db.Statement == nil {
		return nil
	}
	return rawPool(db.Statement.ConnPool)
}

func rawPool(pool gorm.ConnPool) gorm.ConnPool {
	switch p := pool.(type) {
	case *scopedPool:
		return rawPool(p.ConnPool)
	case *gorm.PreparedStmtTX:
		return rawPool(p.Tx)
	default:
		return pool
	}
}

func poolState(pool gorm.ConnPool) *state {
	switch p := pool.(type) {
	case *scopedPool:
		return p.state
	case *gorm.PreparedStmtTX:
		return poolState(p.Tx)
	default:
		return nil
	}
}

// Match 拒绝把一个事务的上下文用于另一个事务句柄。
func Match(ctx context.Context, db *gorm.DB) error {
	if tx, _, ok := Active(ctx); ok && TransactionPool(tx) != TransactionPool(db) {
		return ErrTxMismatch
	}
	return nil
}

// EnsureActive 拒绝已由事务拥有者关闭的槽；不将过期槽解释为无事务。
func EnsureActive(ctx context.Context) error {
	if ctx == nil {
		return nil
	}
	s, ok := ctx.Value(ctxKey{}).(state)
	if !ok || s.scope == nil {
		return nil
	}
	s.scope.mu.Lock()
	defer s.scope.mu.Unlock()
	if s.scope.closed {
		return ErrTxClosed
	}
	return nil
}

// Close 由新建事务的拥有者调用；嵌套复用层不得关闭外层槽。
// 不跟踪绕过统一入口的手工 Commit/Rollback。
func Close(ctx context.Context) {
	if ctx == nil {
		return
	}
	if s, ok := ctx.Value(ctxKey{}).(state); ok && s.scope != nil {
		s.scope.mu.Lock()
		s.scope.closed = true
		s.scope.mu.Unlock()
	}
}

func (s *scopeSlot) get() string {
	if s == nil {
		return ""
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.projectID
}

// bindIfEmpty 在槽位尚无工程作用域时绑定 projectID；
// 若已绑定为同一工程返回 true；若已绑定为其他工程返回 false（调用方须报 ErrProjectScopeMismatch）。
func (s *scopeSlot) bindIfEmpty(projectID string) bool {
	if s == nil {
		return false
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return false
	}
	if s.projectID == "" {
		s.projectID = projectID
		return true
	}
	return s.projectID == projectID
}

// state 是挂进 ctx 的事务事实。
type state struct {
	tx    *gorm.DB
	scope *scopeSlot
	ctx   context.Context
}

// ctxKey 是本包在 ctx 中的私有键。
type ctxKey struct{}

const stateSetting = "go_wp:txctx:state"

// inheritedContext 保留调用方取消信号与值，只为丢失的事务事实补回原事务上下文。
type inheritedContext struct {
	context.Context
	transaction context.Context
}

func (c inheritedContext) Value(key any) any {
	if value := c.Context.Value(key); value != nil {
		return value
	}
	return c.transaction.Value(key)
}

// Context 从事务句柄恢复共享槽和提交回调上下文；GORM 派生句柄须仍使用同一 ConnPool。
// 已有上下文事务优先，不从另一个句柄切换事务。
func Context(ctx context.Context, db *gorm.DB) context.Context {
	if ctx == nil {
		ctx = context.Background()
	}
	if InTx(ctx) || db == nil || db.Statement == nil {
		return ctx
	}
	if s := poolState(db.Statement.ConnPool); s != nil {
		return inheritedContext{Context: ctx, transaction: s.ctx}
	}
	if value, ok := db.Statement.Settings.Load(stateSetting); ok {
		if s, ok := value.(state); ok && s.tx != nil && s.tx.Statement != nil &&
			TransactionPool(s.tx) == TransactionPool(db) && s.ctx != nil {
			return inheritedContext{Context: ctx, transaction: s.ctx}
		}
	}
	return ctx
}

// With 把活跃事务 tx（及可选的 RLS projectID）挂入 ctx，返回新 ctx。
//
// projectID 为空表示该事务不绑定工程作用域（普通事务）。
// 若 ctx 中已挂载同一个 tx，则复用其共享 scopeSlot（仅在原本为空时补写 projectID，
// 不覆盖已绑定的工程作用域）。
func With(ctx context.Context, tx *gorm.DB, projectID string) context.Context {
	if ctx == nil {
		ctx = context.Background()
	}
	if tx == nil {
		return ctx
	}
	ctx = Context(ctx, tx)
	if prev, found := ctx.Value(ctxKey{}).(state); found && prev.tx != nil && prev.scope != nil &&
		(prev.tx == tx || (prev.tx.Statement != nil && tx.Statement != nil && TransactionPool(prev.tx) == TransactionPool(tx))) {
		if projectID != "" {
			prev.scope.bindIfEmpty(projectID)
		}
		return attach(ctx, tx, prev.scope)
	}
	return attach(ctx, tx, &scopeSlot{projectID: projectID})
}

func attach(ctx context.Context, tx *gorm.DB, scope *scopeSlot) context.Context {
	s := state{tx: tx, scope: scope}
	scoped := context.WithValue(ctx, ctxKey{}, s)
	s.ctx = scoped
	if tx.Statement != nil {
		if pool, ok := tx.Statement.ConnPool.(*scopedPool); ok {
			pool.state = &s
		} else if committer, ok := tx.Statement.ConnPool.(gorm.TxCommitter); ok {
			tx.Statement.ConnPool = &scopedPool{ConnPool: tx.Statement.ConnPool, TxCommitter: committer, state: &s}
		}
		tx.Statement.Settings.Store(stateSetting, s)
	}
	return scoped
}

// ActiveSubject 返回当前事务绑定的主体、操作人与站点；ok 表示主体已绑定。
func ActiveSubject(ctx context.Context) (subjectID string, actorID uint64, siteID string, ok bool) {
	if ctx == nil {
		return "", 0, "", false
	}
	s, found := ctx.Value(ctxKey{}).(state)
	if !found || s.scope == nil || s.tx == nil {
		return "", 0, "", false
	}
	s.scope.mu.Lock()
	defer s.scope.mu.Unlock()
	return s.scope.subjectID, s.scope.actorID, s.scope.siteID, s.scope.subjectID != ""
}

// BindSubject 一次绑定主体与操作人；同值复用，异值或空值拒绝。这里不证明权限。
func BindSubject(ctx context.Context, subjectID string, actorID uint64) bool {
	if ctx == nil || subjectID == "" || actorID == 0 {
		return false
	}
	s, found := ctx.Value(ctxKey{}).(state)
	if !found || s.tx == nil || s.scope == nil {
		return false
	}
	s.scope.mu.Lock()
	defer s.scope.mu.Unlock()
	if s.scope.closed || (s.scope.actorID != 0 && s.scope.actorID != actorID) {
		return false
	}
	if s.scope.subjectID == "" {
		s.scope.subjectID, s.scope.actorID = subjectID, actorID
	}
	return s.scope.subjectID == subjectID && s.scope.actorID == actorID
}

// BindActor 为无主体目录事务一次绑定操作人，后续绑定主体也不得更换操作人。
func BindActor(ctx context.Context, actorID uint64) bool {
	if ctx == nil || actorID == 0 {
		return false
	}
	s, found := ctx.Value(ctxKey{}).(state)
	if !found || s.tx == nil || s.scope == nil {
		return false
	}
	s.scope.mu.Lock()
	defer s.scope.mu.Unlock()
	if s.scope.closed || (s.scope.actorID != 0 && s.scope.actorID != actorID) {
		return false
	}
	s.scope.actorID = actorID
	return true
}

// BindSite 在已绑定主体的事务内一次绑定站点；同值复用，异值或空值拒绝。
func BindSite(ctx context.Context, siteID string) bool {
	if ctx == nil || siteID == "" {
		return false
	}
	s, found := ctx.Value(ctxKey{}).(state)
	if !found || s.tx == nil || s.scope == nil {
		return false
	}
	s.scope.mu.Lock()
	defer s.scope.mu.Unlock()
	if s.scope.closed {
		return false
	}
	if s.scope.subjectID == "" {
		return false
	}
	if s.scope.siteID == "" {
		s.scope.siteID = siteID
	}
	return s.scope.siteID == siteID
}

// BindProject 将当前活跃事务的共享工程作用域槽位绑定为 projectID。
//
// 返回 false 表示不在活跃事务中，或槽位已绑定到其他工程（不得静默切换）。
func BindProject(ctx context.Context, projectID string) bool {
	if ctx == nil || projectID == "" {
		return false
	}
	s, found := ctx.Value(ctxKey{}).(state)
	if !found || s.tx == nil || s.scope == nil {
		return false
	}
	return s.scope.bindIfEmpty(projectID)
}

// Active 返回 ctx 中当前活跃的事务句柄与绑定的 projectID；不在事务中时 ok 为 false。
func Active(ctx context.Context) (tx *gorm.DB, projectID string, ok bool) {
	if ctx == nil {
		return nil, "", false
	}
	s, found := ctx.Value(ctxKey{}).(state)
	if !found || s.tx == nil {
		return nil, "", false
	}
	return s.tx, s.scope.get(), true
}

// InTx 判断当前 ctx 是否处于活跃数据库事务中。
func InTx(ctx context.Context) bool {
	_, _, ok := Active(ctx)
	return ok
}
