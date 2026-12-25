package unit

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"testing"

	pagemodel "go_wp/internal/module/page/model"

	"go_wp/public/test/support"
	"gorm.io/gorm"
)

const blockRefProjectID = "9f2c1d40-0000-4000-8000-000000000068"
const blockRefSiteID = "9f2c1d40-0000-4000-8000-000000000069"

const oldBlockRefCond = `draft_document::text LIKE '%"blockId": "' || ?::text || '"%'`

const newBlockRefCond = `jsonb_path_query_array(draft_document, '$.**.blockId') @> jsonb_build_array(?::text)`

const blockRefTailCond = ``

type blockRefDocCase struct {
	name    string
	doc     string
	deleted bool
}

func blockRefDocCases(target, other string) []blockRefDocCase {
	return []blockRefDocCase{
		{
			name: "顶层 globalref 引用",
			doc:  fmt.Sprintf(`{"settings":{},"root":[{"id":"n1","type":"core.globalref","props":{"blockId":"%s"}}]}`, target),
		},
		{
			name: "容器内两层嵌套引用",
			doc:  fmt.Sprintf(`{"settings":{},"root":[{"id":"n1","type":"core.section","props":{},"children":[{"id":"n2","type":"core.globalref","props":{"blockId":"%s"}}]}]}`, target),
		},
		{
			name: "容器内三层嵌套引用",
			doc:  fmt.Sprintf(`{"settings":{},"root":[{"id":"n1","type":"core.section","props":{},"children":[{"id":"n2","type":"core.container","props":{},"children":[{"id":"n3","type":"core.globalref","props":{"blockId":"%s"}}]}]}]}`, target),
		},
		{
			name: "settings.structure 页眉绑定",
			doc:  fmt.Sprintf(`{"settings":{"structure":{"headerBlockId":"%s"}},"root":[]}`, target),
		},
		{
			name: "settings.structure 页脚绑定",
			doc:  fmt.Sprintf(`{"settings":{"structure":{"footerBlockId":"%s"}},"root":[]}`, target),
		},
		{
			name: "同页多处引用",
			doc:  fmt.Sprintf(`{"settings":{},"root":[{"id":"n1","type":"core.globalref","props":{"blockId":"%s"}},{"id":"n2","type":"core.globalref","props":{"blockId":"%s"}}]}`, target, other),
		},
		{
			name: "文本值内字面量（不得命中）",
			doc:  fmt.Sprintf(`{"settings":{},"root":[{"id":"t1","type":"core.text","props":{"content":"注意 \"blockId\": \"%s\" 只是字面量"}}]}`, target),
		},
		{
			name: "数字型 blockId（不得按字符串命中）",
			doc:  `{"settings":{},"root":[{"id":"d1","type":"core.globalref","props":{"blockId":12345}}]}`,
		},
		{
			name: "引用其他块",
			doc:  fmt.Sprintf(`{"settings":{},"root":[{"id":"n1","type":"core.globalref","props":{"blockId":"%s"}}]}`, other),
		},
		{
			name: "空文档",
			doc:  `{"settings":{},"root":[]}`,
		},
		{
			name:    "软删页面引用（不得命中）",
			doc:     fmt.Sprintf(`{"settings":{},"root":[{"id":"n1","type":"core.globalref","props":{"blockId":"%s"}}]}`, target),
			deleted: true,
		},
	}
}

func setupBlockRefPages(t *testing.T, target, other string) (*gorm.DB, pagemodel.Model) {
	t.Helper()
	db := support.NewMigratedPGTestDB(t)

	support.SeedProjectRow(t, db, blockRefProjectID, "块引用回归站点")
	if err := db.Exec(
		`INSERT INTO sites (id, project_id, code, name, status, is_default, create_time, update_time)
		 VALUES (?, ?, 'main', '块引用回归站点', 'draft', true, NOW(), NOW())`,
		blockRefSiteID, blockRefProjectID,
	).Error; err != nil {
		t.Fatalf("准备默认站点行失败: %v", err)
	}

	if err := db.Exec(`INSERT INTO pages
		(id, project_id, site_id, kind, content_target_type, draft_path, draft_document, draft_version, stale, create_time, update_time)
		SELECT gen_random_uuid(), $1::uuid, $2::uuid, 'home', 'none', '/p/' || i,
		       jsonb_build_object('settings', '{}'::jsonb, 'root', jsonb_build_array(
		           jsonb_build_object('id','n'||i,'type','core.section','props','{}'::jsonb,'children', jsonb_build_array(
		               jsonb_build_object('id','n'||i||'b','type','core.globalref','props', jsonb_build_object('blockId','blk-'||(i%97))))))),
		       1, false, now(), now()
		  FROM generate_series(1, 20000) AS i`, blockRefProjectID, blockRefSiteID).Error; err != nil {
		t.Fatalf("造无关页面失败: %v", err)
	}

	for _, c := range blockRefDocCases(target, other) {
		deleted := "NULL"
		if c.deleted {
			deleted = "now()"
		}
		stmt := fmt.Sprintf(`INSERT INTO pages
			(id, project_id, site_id, kind, content_target_type, draft_path, draft_document, draft_version, stale, deleted_at, create_time, update_time)
			VALUES (gen_random_uuid(), $3::uuid, $4::uuid, 'home', 'none', $1::text, $2::jsonb, 1, false, %s, now(), now())`, deleted)
		if err := db.Exec(stmt, "/case/"+c.name, c.doc, blockRefProjectID, blockRefSiteID).Error; err != nil {
			t.Fatalf("插入样本页面(%s)失败: %v", c.name, err)
		}
	}
	if err := db.Exec("ANALYZE pages").Error; err != nil {
		t.Fatalf("ANALYZE 失败: %v", err)
	}
	return db, *pagemodel.NewPageModel(db)
}

func queryIDs(t *testing.T, db *gorm.DB, cond string, args ...any) []string {
	t.Helper()
	var ids []string
	if err := db.Raw("SELECT id::text FROM pages WHERE deleted_at IS NULL AND ("+cond+") ORDER BY id::text", args...).
		Scan(&ids).Error; err != nil {
		t.Fatalf("查询失败: %v", err)
	}
	sort.Strings(ids)
	return ids
}

func TestPageBlockReferenceJSONBEquivalence(t *testing.T) {
	const target, other = "blk-target-0001", "blk-other-0002"
	db, m := setupBlockRefPages(t, target, other)
	ctx := context.Background()

	for _, blockID := range []string{target, other, "12345", "blk-target-0001-miss", ""} {
		t.Run("blockID="+blockID, func(t *testing.T) {
			oldIDs := queryIDs(t, db, oldBlockRefCond, blockID)
			newIDs := queryIDs(t, db, newBlockRefCond, blockID)
			if strings.Join(oldIDs, ",") != strings.Join(newIDs, ",") {
				t.Fatalf("结果集不一致 | 旧(LIKE)=%v | 新(JSONB)=%v", oldIDs, newIDs)
			}
			count, err := m.CountBlockReference(ctx, blockRefProjectID, blockID)
			if err != nil {
				t.Fatalf("CountBlockReference 失败: %v", err)
			}
			if int(count) != len(oldIDs) {
				t.Fatalf("CountBlockReference=%d 与旧查询命中 %d 不一致", count, len(oldIDs))
			}
			t.Logf("blockID=%q 命中 %d 条，新旧结果集一致", blockID, len(oldIDs))
		})
	}
}

func TestPageMarkStaleForBlockUsesDependencies(t *testing.T) {
	db := support.NewMigratedPGTestDB(t)
	support.SeedProjectRow(t, db, blockRefProjectID, "块依赖失效站点")
	if err := db.Exec(
		`INSERT INTO sites (id, project_id, code, name, status, is_default, create_time, update_time)
		 VALUES (?, ?, 'main', '块依赖失效站点', 'draft', true, NOW(), NOW())`,
		blockRefSiteID, blockRefProjectID,
	).Error; err != nil {
		t.Fatalf("准备默认站点行失败: %v", err)
	}
	ctx := context.Background()
	m := pagemodel.NewPageModel(db)

	const target = "blk-target-0001"
	var pageA, pageB string
	if err := db.Raw(`INSERT INTO pages (id, project_id, site_id, kind, content_target_type, draft_path, draft_document, draft_version, stale, create_time, update_time)
		VALUES (gen_random_uuid(), $1::uuid, $2::uuid, 'home', 'none', '/dep-a', '{"settings":{},"root":[]}', 1, false, now(), now()) RETURNING id::text`, blockRefProjectID, blockRefSiteID).Scan(&pageA).Error; err != nil {
		t.Fatalf("造页面 A 失败: %v", err)
	}
	if err := db.Raw(`INSERT INTO pages (id, project_id, site_id, kind, content_target_type, draft_path, draft_document, draft_version, stale, create_time, update_time)
		VALUES (gen_random_uuid(), $1::uuid, $2::uuid, 'home', 'none', '/dep-b', '{"settings":{},"root":[]}', 1, false, now(), now()) RETURNING id::text`, blockRefProjectID, blockRefSiteID).Scan(&pageB).Error; err != nil {
		t.Fatalf("造页面 B 失败: %v", err)
	}
	artifactA, artifactB := "11111111-1111-4111-8111-111111111111", "22222222-2222-4222-8222-222222222222"
	for _, pair := range []struct{ artifact, page, hash string }{
		{artifactA, pageA, "hash-a"}, {artifactB, pageB, "hash-b"},
	} {
		if err := db.Exec(`INSERT INTO page_artifacts
			(id, page_id, version, source_document, page_document_schema_version, source_hash, build_input_hash,
			 artifact_provider, artifact_key, artifact_hash, compiler_version, registry_version, manifest,
			 created_by, create_time, lang)
			VALUES ($1::uuid, $2::uuid, 1, '{}'::jsonb, 1, $3, $3, 'local', $3, $3, 'v1', 'r1', '{}'::jsonb,
			 '00000000-0000-0000-0000-000000000000'::uuid, now(), 'zh-CN')`,
			pair.artifact, pair.page, pair.hash).Error; err != nil {
			t.Fatalf("造页面产物失败: %v", err)
		}
		if err := db.Exec(`UPDATE pages SET active_artifact_id = $1::uuid WHERE id = $2::uuid`, pair.artifact, pair.page).Error; err != nil {
			t.Fatalf("绑定页面产物失败: %v", err)
		}
	}
	if err := db.Exec(`INSERT INTO page_dependencies (page_id, artifact_id, dependency_kind, dependency_key, revision, last_checked)
		VALUES ($1::uuid, $2::uuid, 'block', $3, NULL, now()),
		       ($4::uuid, $5::uuid, 'block', 'block:blk-other', NULL, now())`,
		pageA, artifactA, "block:"+target, pageB, artifactB).Error; err != nil {
		t.Fatalf("写 page_dependencies 失败: %v", err)
	}
	ids, err := m.MarkStaleForBlock(ctx, blockRefProjectID, target)
	if err != nil {
		t.Fatalf("MarkStaleForBlock 失败: %v", err)
	}
	if len(ids) != 1 || ids[0] != pageA {
		t.Fatalf("只应标记依赖 block:%s 的页面 A，实际 %v", target, ids)
	}
	var staleB bool
	if err := db.Raw(`SELECT stale FROM pages WHERE id = $1::uuid`, pageB).Scan(&staleB).Error; err != nil {
		t.Fatalf("读取页面 B stale 失败: %v", err)
	}
	if staleB {
		t.Fatalf("未依赖目标块的页面 B 不应被标记 stale")
	}
}

func TestPageBlockReferenceIndexUsed(t *testing.T) {
	const target = "blk-target-0001"
	db, _ := setupBlockRefPages(t, target, "blk-other-0002")

	plan := explainBlockRef(t, db, newBlockRefCond, target)
	if !strings.Contains(plan, "idx_pages_blockref") {
		t.Fatalf("JSONB 块引用查询应使用 idx_pages_blockref | EXPLAIN: %s", plan)
	}
	oldPlan := explainBlockRef(t, db, oldBlockRefCond, target)
	if strings.Contains(oldPlan, "idx_pages_blockref") {
		t.Fatalf("旧 LIKE 写法不应命中块引用索引 | EXPLAIN: %s", oldPlan)
	}
}

func explainBlockRef(t *testing.T, db *gorm.DB, cond string, args ...any) string {
	t.Helper()
	var lines []string
	q := "EXPLAIN (COSTS OFF) SELECT id FROM pages WHERE deleted_at IS NULL AND (" + cond + ")"
	if err := db.Raw(q, args...).Scan(&lines).Error; err != nil {
		t.Fatalf("EXPLAIN 失败: %v", err)
	}
	return strings.Join(lines, " ; ")
}
