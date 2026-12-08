package database

import (
	"testing"

	"gorm.io/gorm"
)

// benchStubHandle 构造一个不带任何真实连接的 *gorm.DB：
// stubDialector.Initialize 是空实现，gorm.Open 也不会 Ping（ConnPool 为 nil），
// 因此这条路径不需要 PostgreSQL —— 基准只测「取句柄」本身，不查询、不连库。
func benchStubHandle(b *testing.B) *gorm.DB {
	b.Helper()
	db, err := gorm.Open(stubDialector{name: "mysql"}, &gorm.Config{})
	if err != nil {
		b.Fatalf("构造 stub 方言失败: %v", err)
	}
	return db
}

// BenchmarkGetDB 测 GetDB 的动作成本：atomic.Pointer 加载 + nil 判定 + 返回。
//
// 前提：句柄非 nil 才走生产热路径。这里用 stub 方言把 dbPtr 填上，
// 与生产的唯一差异是不存在真实连接（GetDB 本身也不碰连接）。
func BenchmarkGetDB(b *testing.B) {
	db := benchStubHandle(b)
	dbPtr.Store(db)
	b.Cleanup(func() { dbPtr.Store(nil) })

	if _, err := GetDB(); err != nil {
		b.Fatalf("基准前提不成立：句柄应可用: %v", err)
	}

	b.ReportAllocs()
	b.ResetTimer()
	b.RunParallel(func(pb *testing.PB) {
		var handle *gorm.DB
		for pb.Next() {
			handle, _ = GetDB()
		}
		_ = handle
	})
}
