package casbin

import (
	"testing"

	casbinlib "github.com/casbin/casbin/v3"
	"github.com/casbin/casbin/v3/model"
)

// benchEnforcer 用内置 RBAC 模型构造一个不接数据库的 SyncedEnforcer。
//
// GetEnforcer 只做 atomic.Pointer 加载，句柄是否加载过策略不影响取句柄成本，
// 所以这里只要一个非 nil 句柄即可，不需要 PostgreSQL、不需要 InitCasbin。
func benchEnforcer(b *testing.B) *casbinlib.SyncedEnforcer {
	b.Helper()
	m, err := model.NewModelFromString(rbacModel)
	if err != nil {
		b.Fatalf("构造 Casbin 模型失败: %v", err)
	}
	e, err := casbinlib.NewSyncedEnforcer(m)
	if err != nil {
		b.Fatalf("构造 Casbin Enforcer 失败: %v", err)
	}
	return e
}

// BenchmarkGetEnforcer 测鉴权热路径的第一步：取 Enforcer 句柄。
// 成本构成只有 atomic.Pointer 加载 + nil 判定，无锁、无分配。
func BenchmarkGetEnforcer(b *testing.B) {
	enforcerPtr.Store(benchEnforcer(b))
	b.Cleanup(func() { enforcerPtr.Store(nil) })

	if GetEnforcer() == nil {
		b.Fatal("基准前提不成立：句柄应可用")
	}

	b.ReportAllocs()
	b.ResetTimer()
	b.RunParallel(func(pb *testing.PB) {
		var e *casbinlib.SyncedEnforcer
		for pb.Next() {
			e = GetEnforcer()
		}
		_ = e
	})
}
