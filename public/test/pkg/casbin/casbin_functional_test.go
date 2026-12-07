package casbin_test

import (
	"testing"

	pkgcasbin "go_wp/pkg/casbin"
	"go_wp/pkg/database"
)

func TestCasbinInitAndCloseWithSQLite(t *testing.T) {
	t.Cleanup(func() {
		if err := pkgcasbin.Close(); err != nil {
			t.Fatalf("关闭 Casbin 失败: %v", err)
		}
		if err := database.Close(); err != nil {
			t.Fatalf("关闭数据库失败: %v", err)
		}
	})

	if err := database.Init(database.Config{
		Driver:       "postgres",
		DBName:       "wp_test",
		Host:         "127.0.0.1",
		Port:         5432,
		User:         "root",
		Password:     "root",
		MaxIdleConns: 1,
		MaxOpenConns: 1,
		ServerMode:   "test",
	}); err != nil {
		t.Fatalf("初始化数据库失败: %v", err)
	}

	if err := pkgcasbin.Init(); err != nil {
		t.Fatalf("初始化 Casbin 失败: %v", err)
	}

	enforcer := pkgcasbin.GetEnforcer()
	if enforcer == nil {
		t.Fatalf("Casbin Enforcer 不应为空")
	}

	if err := pkgcasbin.Close(); err != nil {
		t.Fatalf("关闭 Casbin 失败: %v", err)
	}

	if pkgcasbin.GetEnforcer() != nil {
		t.Fatalf("关闭后 Enforcer 应被清空")
	}
}
