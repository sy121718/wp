package schema

import (
	"strings"
	"testing"
)

// order.txt 必须恰好覆盖「有系统数据段」的表，且不得指向不存在的表文件：
// 少一张 → 该表系统数据静默不装载；多一张 → 启动时 panic 或读到空段。
func TestOrderCoversEveryDataTable(t *testing.T) {
	files := tableFiles()
	have := map[string]bool{}
	withData := map[string]bool{}
	for _, name := range files {
		table := name[len("tables/") : len(name)-len(".sql")]
		have[table] = true
		if len(dataSectionsOf(table)) > 0 {
			withData[table] = true
		}
	}
	ordered := map[string]bool{}
	for _, table := range order() {
		if !have[table] {
			t.Errorf("order.txt 指向不存在的表：%s", table)
			continue
		}
		if ordered[table] {
			t.Errorf("order.txt 重复登记：%s", table)
		}
		ordered[table] = true
	}
	for table := range withData {
		if !ordered[table] {
			t.Errorf("表 %s 有系统数据但不在 order.txt 里", table)
		}
	}
	for table := range ordered {
		if !withData[table] {
			t.Errorf("order.txt 登记了没有系统数据的表：%s", table)
		}
	}
}

func TestDigestAndVersionAreStable(t *testing.T) {
	first, second := Digest(), Digest()
	if first != second {
		t.Fatalf("摘要不稳定：%s vs %s", first, second)
	}
	if len(first) != 64 {
		t.Fatalf("摘要长度应为 64，实际 %d", len(first))
	}
	if got, want := Version(), "schema-"+first[:8]; got != want {
		t.Fatalf("版本号与摘要不同源：%s vs %s", got, want)
	}
}

// 词条真源在 public/lang（go:embed），sys_i18n 不再有数据段：
// 把词条写回 SQL 会被这条抓住，避免出现两份终态快照。
func TestI18nDataMovedToLangPackages(t *testing.T) {
	if raw := TableDataSQL("sys_i18n"); raw != "" {
		t.Fatalf("sys_i18n 不应再有系统数据段（读到 %d 字节）：词条真源是 public/lang", len(raw))
	}
	if shards := tableDataFiles("sys_i18n"); len(shards) != 0 {
		t.Fatalf("sys_i18n 不应再有数据分片：%v", shards)
	}
}

// 资源直接保存展示路径与授权目标，旧菜单表与关联触发器不能重新参与种子装载。
func TestResourceCatalogOwnsNavigationAndAuthorization(t *testing.T) {
	for _, name := range tableFiles() {
		switch name {
		case "tables/sys_menus.sql", "tables/sys_menu_permission.sql", "tables/sys_permission.sql":
			t.Errorf("旧表仍参与装载：%s", name)
		}
	}
	if strings.Contains(mustRead("base.sql"), "sys_menus_sync_menu_permission") {
		t.Error("不再需要菜单关联同步触发器")
	}
	rows := TableDataSQL("sys_resource")
	if !strings.Contains(rows, "'/admin/menus'") {
		t.Error("统一资源种子中缺少 /admin/menus")
	}
	for _, tc := range []struct{ code, target, page string }{
		{"inventory:warehouse_list", "/admin/inventory/warehouses", "/admin/inventory/warehouses"},
		{"inventory:stock_list", "/api/inventory/stock/list", "/admin/inventory/skus"},
	} {
		_, rest, found := strings.Cut(rows, "'"+tc.code+"'")
		row, _, _ := strings.Cut(rest, "\n")
		_, navigation, authorized := strings.Cut(row, "'"+tc.target+"', 'GET'")
		if !found || !authorized || !strings.Contains(navigation, "'"+tc.page+"', 'GET'") {
			t.Errorf("%s 应以 GET %s 授权并导航到 GET %s", tc.code, tc.target, tc.page)
		}
	}
	if strings.Contains(rows, "'/api/inventory/warehouse/list'") {
		t.Error("仓库列表已按页面授权，资源种子不得保留旧接口")
	}
}

func TestTableStructureSQL(t *testing.T) {
	for _, names := range [][]string{nil, {""}, {"../base"}, {"not_in_schema"}, {"ai_task", "ai_task"}, {"ai_task.sql"}} {
		if text, err := TableStructureSQL(names); err == nil || text != "" {
			t.Errorf("未拒绝非法结构集合 %q", names)
		}
	}
	ddl, err := TableStructureSQL([]string{"ai_task_event", "ai_task", "sys_resource"})
	if err != nil {
		t.Fatal(err)
	}
	sorted, err := TableStructureSQL([]string{"sys_resource", "ai_task", "ai_task_event"})
	if err != nil || sorted != ddl {
		t.Fatal("结构装载顺序依赖调用方入参")
	}
	if strings.Contains(ddl, "INSERT INTO") || strings.Contains(ddl, "CREATE TABLE public.projects") || !strings.Contains(ddl, "CREATE TABLE public.ai_task_event") || !strings.Contains(ddl, "REFERENCES public.ai_task") {
		t.Fatal("结构导出遗漏外键或包含多余的系统数据和工程表")
	}
}
