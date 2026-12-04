package feature

import (
	"testing"

	"gorm.io/gorm"

	"go_wp/public/test/support"
)

// TestHarnessUsesMigratedTemplateClone 验证夹具走模板库克隆而不是逐用例重放 schema。
func TestHarnessUsesMigratedTemplateClone(t *testing.T) {
	h := support.NewTestkitHarness(t)
	db := h.DB()
	if db == nil {
		t.Fatal("NewTestkitHarness 必须注入已迁移的数据库")
	}

	var current string
	if err := db.Raw("SELECT current_database()").Scan(&current).Error; err != nil {
		t.Fatalf("查询当前库失败: %v", err)
	}
	if current == "" {
		t.Fatal("当前库名为空")
	}
	if len(current) < 3 || current[:2] != "t_" {
		t.Fatalf("夹具应使用一次性克隆库（t_ 前缀），实际 %q", current)
	}

	tpl := support.MigratedTemplateName(t)
	if tpl == "" {
		t.Fatal("模板库名不应为空")
	}
	if current == tpl {
		t.Fatalf("测试不应直接跑在模板库上: %s", current)
	}

	var tplExists bool
	if err := db.Raw("SELECT EXISTS (SELECT 1 FROM pg_database WHERE datname = ?)", tpl).Scan(&tplExists).Error; err != nil {
		t.Fatalf("查询模板库失败: %v", err)
	}
	if !tplExists {
		t.Fatalf("模板库不存在: %s", tpl)
	}

	// schema 已随模板库载入：抽查本仓新表存在且可写。
	var hasFeatures bool
	if err := db.Raw("SELECT EXISTS (SELECT 1 FROM information_schema.tables WHERE table_schema='public' AND table_name='sys_features')").Scan(&hasFeatures).Error; err != nil {
		t.Fatalf("查询表是否存在失败: %v", err)
	}
	if !hasFeatures {
		t.Fatal("模板库缺少 sys_features，说明没有载入本仓 schema")
	}

	if h.Clock().Now().IsZero() {
		t.Fatal("Harness 假时钟未初始化")
	}
}

// TestHarnessParallelPGIsolation 两个并行夹具各自克隆一份库，互相看不到对方的行。
func TestHarnessParallelPGIsolation(t *testing.T) {
	t.Run("a", func(t *testing.T) {
		t.Parallel()
		h := support.NewTestkitHarness(t)
		insertFeature(t, h.DB(), "isolation-a")

		if n := countFeature(t, h.DB(), "isolation-b"); n != 0 {
			t.Fatalf("a 库看到了 b 库的行: %d", n)
		}
	})

	t.Run("b", func(t *testing.T) {
		t.Parallel()
		h := support.NewTestkitHarness(t)
		insertFeature(t, h.DB(), "isolation-b")

		if n := countFeature(t, h.DB(), "isolation-a"); n != 0 {
			t.Fatalf("b 库看到了 a 库的行: %d", n)
		}
	})
}

func insertFeature(t *testing.T, db *gorm.DB, name string) {
	t.Helper()
	if err := db.Exec(
		`INSERT INTO sys_features (name, scope_type, project_id, user_id, enabled, rollout_pct) VALUES (?, 'global', '', '', true, 100)`,
		name,
	).Error; err != nil {
		t.Fatalf("插入特性开关失败: %v", err)
	}
}

func countFeature(t *testing.T, db *gorm.DB, name string) int64 {
	t.Helper()
	var n int64
	if err := db.Raw(`SELECT count(*) FROM sys_features WHERE name = ?`, name).Scan(&n).Error; err != nil {
		t.Fatalf("统计特性开关失败: %v", err)
	}
	return n
}
