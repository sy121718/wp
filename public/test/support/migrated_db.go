package support

import (
	"testing"

	"gorm.io/gorm"

	"go_wp/public/schema"
)

func NewMigratedPGTestDB(t *testing.T) *gorm.DB {
	t.Helper()

	db, err := newTestDatabase(t, localPGEndpoint(), true, false)
	if err != nil {
		FailIfRequiredPG(t, err)
		t.Skipf("本地 PostgreSQL 不可用，跳过测试：%v", err)
		return nil
	}
	return db
}

func NewMigratedPGTestDBTranslateError(t *testing.T) *gorm.DB {
	t.Helper()
	db, err := newTestDatabase(t, localPGEndpoint(), true, true)
	if err != nil {
		FailIfRequiredPG(t, err)
		t.Skipf("本地 PostgreSQL 不可用，跳过测试：%v", err)
		return nil
	}
	return db
}

// ApplySchema 载入 schema 并把模板库重置成「一个工程都没有」。
//
// schema.Apply 每次都会跑 defaults.sql，而它在「没有工程」时会补一条默认站点（单体开箱即用）。
// 夹具普遍按「工程唯一」组织并自己建工程，所以这里统一在 Apply 之后清掉那条默认站点；
// 需要默认站点本身的用例请直接调 schema.Apply。
func ApplySchema(t *testing.T, db *gorm.DB) {
	t.Helper()
	if db == nil {
		return
	}
	if err := schema.Apply(db); err != nil {
		t.Fatalf("载入 schema 失败: %v", err)
	}
	StripSeededDefaultProject(t, db)
}

// StripSeededDefaultProject 删掉 defaults.sql 播种的「默认站点」。
//
// defaults.sql 每次 Apply 都会在「一个工程都没有」时补一条默认站点（生产要的单体开箱即用），
// 而 feature 夹具普遍把「工程唯一」当作隐含前提、随后自己建工程：两条叠在一起就变成两个工程，
// 任何没显式传 projectID 的查询都会退化成 ErrProjRequired。需要单工程前提的夹具先调这个。
func StripSeededDefaultProject(t *testing.T, db *gorm.DB) {
	t.Helper()
	if db == nil {
		return
	}
	const defaultSite = `'00000000-0000-0000-0000-000000000001'::uuid`
	// 默认站点在 defaults.sql 里连默认内容模板一起播种，删工程前先按外键顺序清子表。
	stmts := []string{
		`DELETE FROM content_template_component_pins WHERE template_id IN (SELECT id FROM content_templates WHERE project_id = ` + defaultSite + `)`,
		`DELETE FROM content_template_versions WHERE template_id IN (SELECT id FROM content_templates WHERE project_id = ` + defaultSite + `)`,
		`DELETE FROM content_templates WHERE project_id = ` + defaultSite,
		`DELETE FROM projects WHERE id = ` + defaultSite,
	}
	for _, stmt := range stmts {
		if err := db.Exec(stmt).Error; err != nil {
			t.Fatalf("清理默认站点工程失败：%v", err)
		}
	}
}

// BoolPtr 给需要区分「没传」与「显式 false」的请求字段取地址。
func BoolPtr(v bool) *bool { return &v }

func SeedProjectRow(t *testing.T, db *gorm.DB, id, name string) {
	t.Helper()
	if name == "" {
		name = "测试站点"
	}
	if err := db.Exec(
		"INSERT INTO projects (id, name, settings, create_time, update_time) VALUES (?, ?, '{}'::jsonb, NOW(), NOW())",
		id, name,
	).Error; err != nil {
		t.Fatalf("准备工程行失败：%v", err)
	}
}
