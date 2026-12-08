package support

import (
	"fmt"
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
	if err := stripSeededDefaultProject(db); err != nil {
		t.Fatalf("清理默认站点工程失败：%v", err)
	}
}

// stripSeededDefaultProject 按外键依赖把默认站点工程连根删干净。
//
// 依赖表是**从系统目录现查**的，不写死表名：defaults.sql 播什么（内容模板、版本、组件钉、
// 演示门面…）由 schema 演进决定，写死清单会在下一次新增外键时静默失效（表现为模板库建不起来）。
func stripSeededDefaultProject(db *gorm.DB) error {
	const defaultSite = `'00000000-0000-0000-0000-000000000001'::uuid`
	type fk struct {
		Table  string
		Column string
	}
	var fks []fk
	if err := db.Raw(`
		SELECT tc.table_name AS table, kcu.column_name AS column
		FROM information_schema.table_constraints tc
		JOIN information_schema.key_column_usage kcu
		  ON kcu.constraint_name = tc.constraint_name AND kcu.table_schema = tc.table_schema
		JOIN information_schema.constraint_column_usage ccu
		  ON ccu.constraint_name = tc.constraint_name AND ccu.table_schema = tc.table_schema
		WHERE tc.constraint_type = 'FOREIGN KEY' AND ccu.table_name = 'projects'`).Scan(&fks).Error; err != nil {
		return err
	}
	// 两轮：第一轮清直接子表，第二轮清挂在子表上的孙表（如版本 → 组件钉）。
	for round := 0; round < 2; round++ {
		for _, f := range fks {
			stmt := fmt.Sprintf("DELETE FROM %s WHERE %s = %s", f.Table, f.Column, defaultSite)
			if err := db.Exec(stmt).Error; err != nil {
				return err
			}
		}
	}
	return db.Exec("DELETE FROM projects WHERE id = " + defaultSite).Error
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
