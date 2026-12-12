package support

import (
	"testing"

	"go_wp/public/schema"
)

// 拓扑序必须由 FK 图算出，且与边的输入顺序无关 ——
// 旧实现直接照 information_schema 的返回顺序删，删父表时子表可能还在，
// 于是撞 content_template_versions_template_id_fkey。
func TestDeleteOrderPutsChildrenBeforeParents(t *testing.T) {
	edges := []fkEdge{
		{ChildTable: "content_templates", ChildColumn: "project_id", ParentTable: "projects", ParentColumn: "id"},
		{ChildTable: "content_template_versions", ChildColumn: "template_id", ParentTable: "content_templates", ParentColumn: "id"},
		{ChildTable: "content_template_component_pins", ChildColumn: "template_id", ParentTable: "content_templates", ParentColumn: "id"},
		{ChildTable: "document_snapshots", ChildColumn: "source_template_version_id", ParentTable: "content_template_versions", ParentColumn: "id"},
	}

	indexOf := func(order []string, table string) int {
		for i, item := range order {
			if item == table {
				return i
			}
		}
		return -1
	}

	first := deleteOrder(edges)
	for _, pair := range [][2]string{
		{"content_template_versions", "content_templates"},
		{"content_template_component_pins", "content_templates"},
		{"document_snapshots", "content_template_versions"},
		{"content_templates", "projects"},
	} {
		child, parent := indexOf(first, pair[0]), indexOf(first, pair[1])
		if child < 0 || parent < 0 {
			t.Fatalf("顺序里缺表：%v（%s / %s）", first, pair[0], pair[1])
		}
		if child > parent {
			t.Fatalf("子表 %s 排在父表 %s 之后：%v", pair[0], pair[1], first)
		}
	}
	if last := first[len(first)-1]; last != seedRootTable {
		t.Fatalf("根表必须最后删，实际顺序尾部是 %s：%v", last, first)
	}

	// 同一张图换个输入顺序，结果必须一模一样（信息 schema 的行序不保证）。
	shuffled := []fkEdge{edges[3], edges[1], edges[0], edges[2]}
	second := deleteOrder(shuffled)
	if len(second) != len(first) {
		t.Fatalf("同一张图给出不同长度的顺序：%v vs %v", first, second)
	}
	for i := range first {
		if first[i] != second[i] {
			t.Fatalf("表的输入顺序改变了删除顺序：%v vs %v", first, second)
		}
	}
}

// 真实库上一遍删到底：默认站点连带的子行、孙行都要清干净，且重复调用幂等。
func TestStripSeededDefaultProjectIsDeterministicAndIdempotent(t *testing.T) {
	db := NewMigratedPGTestDB(t)
	if db == nil {
		return
	}
	// 模板库按空工程起步，再 Apply 一次把 defaults.sql 的默认站点与默认内容模板播回来，
	// 这样删的就是一棵「工程 → 内容模板 → 模板版本」的真树。
	if err := schema.Apply(db); err != nil {
		t.Fatalf("载入 schema 失败: %v", err)
	}

	countRows := func(sql string) int64 {
		var n int64
		if err := db.Raw(sql).Scan(&n).Error; err != nil {
			t.Fatalf("计数失败: %v", err)
		}
		return n
	}
	if got := countRows(`SELECT count(*) FROM projects`); got != 1 {
		t.Fatalf("前置条件不成立：默认站点应有 1 个工程，实际 %d", got)
	}
	if got := countRows(`SELECT count(*) FROM content_templates`); got == 0 {
		t.Fatalf("前置条件不成立：defaults.sql 没有播默认内容模板")
	}
	if got := countRows(`SELECT count(*) FROM content_template_versions`); got == 0 {
		t.Fatalf("前置条件不成立：defaults.sql 没有播模板版本（孙表缺失就无法验证外键顺序）")
	}

	for round := 1; round <= 2; round++ {
		if err := stripSeededDefaultProject(db); err != nil {
			t.Fatalf("第 %d 次清理默认站点失败（外键顺序问题会在这里以 SQLSTATE 23503 暴露）: %v", round, err)
		}
		if got := countRows(`SELECT count(*) FROM projects`); got != 0 {
			t.Fatalf("第 %d 次清理后仍有 %d 个工程", round, got)
		}
		if got := countRows(`SELECT count(*) FROM content_templates`); got != 0 {
			t.Fatalf("第 %d 次清理后仍残留 %d 条内容模板", round, got)
		}
		if got := countRows(`SELECT count(*) FROM content_template_versions`); got != 0 {
			t.Fatalf("第 %d 次清理后仍残留 %d 条模板版本", round, got)
		}
	}

	// 兜底口径：所有指向 projects 的表里都不能再有默认站点这一行。
	edges, err := singleColumnForeignKeys(db)
	if err != nil {
		t.Fatalf("读取外键图失败: %v", err)
	}
	for _, edge := range edges {
		if edge.ParentTable != seedRootTable {
			continue
		}
		sql := "SELECT count(*) FROM " + quoteIdent(edge.ChildTable) +
			" WHERE " + quoteIdent(edge.ChildColumn) + "::text = '" + seededProjectID + "'"
		if got := countRows(sql); got != 0 {
			t.Fatalf("%s.%s 仍残留 %d 行默认站点数据", edge.ChildTable, edge.ChildColumn, got)
		}
	}
}

func TestStripSeededDefaultProjectPreservesOtherProject(t *testing.T) {
	db := NewMigratedPGTestDB(t)
	if db == nil {
		return
	}
	if err := schema.Apply(db); err != nil {
		t.Fatal(err)
	}
	const other = "00000000-0000-0000-0000-000000000098"
	SeedProjectRow(t, db, other, "独立工程")
	if err := schema.Apply(db); err != nil {
		t.Fatal(err)
	}
	var before int64
	if err := db.Table("content_templates").Where("project_id = ?", other).Count(&before).Error; err != nil || before == 0 {
		t.Fatalf("独立工程应有自己的默认模板：%d，%v", before, err)
	}
	StripSeededDefaultProject(t, db)
	var projects, after int64
	if err := db.Table("projects").Where("id = ?", other).Count(&projects).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Table("content_templates").Where("project_id = ?", other).Count(&after).Error; err != nil {
		t.Fatal(err)
	}
	if projects != 1 || before != after {
		t.Fatalf("清理默认工程波及独立工程：工程数 %d，模板 %d → %d", projects, before, after)
	}
}

func TestMigratedDatabaseClonesAreIndependent(t *testing.T) {
	first := NewMigratedPGTestDB(t)
	second := NewMigratedPGTestDB(t)
	const project = "00000000-0000-0000-0000-000000000097"
	SeedProjectRow(t, first, project, "只写第一个库")
	var rows int64
	if err := second.Table("projects").Where("id = ?", project).Count(&rows).Error; err != nil || rows != 0 {
		t.Fatalf("另一个克隆不应看到本用例数据：%d，%v", rows, err)
	}
}
