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

	"gorm.io/gorm"
)

// state 是挂进 ctx 的事务事实。
type state struct {
	tx        *gorm.DB
	projectID string
}

// ctxKey 是本包在 ctx 中的私有键。
type ctxKey struct{}

// With 把活跃事务 tx（及可选的 RLS projectID）挂入 ctx，返回新 ctx。
//
// projectID 为空表示该事务不绑定工程作用域（普通事务）。
func With(ctx context.Context, tx *gorm.DB, projectID string) context.Context {
	if ctx == nil {
		ctx = context.Background()
	}
	if tx == nil {
		return ctx
	}
	return context.WithValue(ctx, ctxKey{}, state{tx: tx, projectID: projectID})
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
	return s.tx, s.projectID, true
}

// InTx 判断当前 ctx 是否处于活跃数据库事务中。
func InTx(ctx context.Context) bool {
	_, _, ok := Active(ctx)
	return ok
}
