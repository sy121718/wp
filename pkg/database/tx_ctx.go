package database

import (
	"context"

	"go_wp/pkg/database/txctx"

	"gorm.io/gorm"
)

// 本文件的职责边界：只做「连接选择 + 官方泛型 API 透出」两件事。
//
// 严禁在这里（或依赖它）造 BaseRepository[T] / BaseCRUDService[T] 泛型增删改查基类：
// 列型、业务规则与事务边界仍归各模块 model/service。Query[T] 只是让下游用一份
// 强类型查询代码同时兼容事务内 / 事务外两种连接来源。
//
// 安全边界：PostgreSQL 的单条 *sql.Tx 不支持多个 goroutine 并发发 SQL。因此在
// InTx(ctx) == true 的事务内**禁止**使用 task.Run / task.Both / task.Map 并发查库，
// 并发聚合一律放在事务外执行（事务内并发会得到 "pq: unexpected ReadyForQuery" 一类错误，
// 或直接把连接搞坏）。

// WithTxCtx 将活跃事务 tx（及可选的 RLS projectID）挂入 ctx，返回新 ctx。
//
// projectID 传空串表示普通事务（不绑定工程作用域）。tx 为 nil 时原样返回 ctx。
func WithTxCtx(ctx context.Context, tx *gorm.DB, projectID string) context.Context {
	return txctx.With(ctx, tx, projectID)
}

// ActiveTx 返回 ctx 中的事务句柄与绑定的 projectID；未绑定事务时 ok 为 false。
// 闭槽仍保留事务事实，防止回退新连接；生命周期校验须调用 EnsureActiveTx。
func ActiveTx(ctx context.Context) (tx *gorm.DB, projectID string, ok bool) {
	return txctx.Active(ctx)
}

// EnsureActiveTx 拒绝已由统一事务拥有者关闭的槽；不证明授权，也不代替 InTx 检查。
func EnsureActiveTx(ctx context.Context) error {
	return txctx.EnsureActive(ctx)
}

// ActiveSubject 返回事务已绑定的主体、操作人与站点；ok 表示主体已绑定。
// 目录治理仅绑定操作人时 ok 为 false，但 actorID 仍返回已绑定值。
func ActiveSubject(ctx context.Context) (subjectID string, actorID uint64, siteID string, ok bool) {
	return txctx.ActiveSubject(ctx)
}

// InTx 判断当前 ctx 是否保存数据库事务事实，闭槽仍为 true 以防回退新连接。
// 生命周期校验须调用 EnsureActiveTx。
func InTx(ctx context.Context) bool {
	return txctx.InTx(ctx)
}

// DB 是统一取库入口：ctx 中存在活跃事务时返回已绑定 ctx 的 tx（自动加入外层事务），
// 否则返回 fallback.WithContext(ctx)。
func DB(ctx context.Context, fallback *gorm.DB) *gorm.DB {
	if tx, _, ok := ActiveTx(ctx); ok {
		return tx.WithContext(ctx)
	}
	if fallback == nil {
		return nil
	}
	if ctx == nil {
		return fallback
	}
	return fallback.WithContext(ctx)
}

// Query 组合事务传播与 GORM v1.31.2 原生泛型 API（gorm.G[T]），让下游 model 只写
// 一份强类型查询即可自动兼容事务内 / 事务外：
//
//	post, err := database.Query[Post](ctx, m.db).Where("id = ?", id).First(ctx)
//
// ctx 中存在活跃事务时走该事务，否则走 fallback。fallback 为 nil 且无活跃事务时
// 得到的是构造在空 gorm.DB 上的查询对象：构造本身不 panic，但任何终端方法都会在
// 空句柄上解引用 nil 而 panic —— 因此 fallback 请传真实连接，nil 只用于「调用方确定
// 此刻必有活跃事务」的场景。
func Query[T any](ctx context.Context, fallback *gorm.DB) gorm.Interface[T] {
	if conn := DB(ctx, fallback); conn != nil {
		return gorm.G[T](conn)
	}
	return gorm.G[T](&gorm.DB{})
}
