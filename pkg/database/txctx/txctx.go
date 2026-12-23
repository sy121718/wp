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
}

// ctxKey 是本包在 ctx 中的私有键。
type ctxKey struct{}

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
	if prev, found := ctx.Value(ctxKey{}).(state); found && prev.tx == tx && prev.scope != nil {
		if projectID != "" {
			prev.scope.bindIfEmpty(projectID)
		}
		return context.WithValue(ctx, ctxKey{}, state{tx: tx, scope: prev.scope})
	}
	return context.WithValue(ctx, ctxKey{}, state{
		tx:    tx,
		scope: &scopeSlot{projectID: projectID},
	})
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
