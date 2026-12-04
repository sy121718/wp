package feature

import (
	"context"
	"testing"

	"go_wp/pkg/i18n"
	"go_wp/public/lang"
	"go_wp/public/test/support"
)

// TestListKeysPageAggregatesAndFilters 验证按 key 聚合的多语言对照视图：
// 一行一个 item_key、各语言译文并排，缺译与「仅看已改」两个筛选命中真实行。
func TestListKeysPageAggregatesAndFilters(t *testing.T) {
	db := support.NewMigratedPGTestDB(t)
	bindGlobalDB(t, db)
	ctx := context.Background()
	langs := []string{lang.LangZhCN, lang.LangEnUS}

	// 只写中文的运营 key：en-US 没有行，用来覆盖缺译筛选与缺译标记。
	const probeKey = "zzGroupProbe"
	if err := i18n.SaveEntry(ctx, i18n.Entry{Key: probeKey, Lang: lang.LangZhCN, Value: "探针"}); err != nil {
		t.Fatalf("写入探针词条失败：%v", err)
	}
	t.Cleanup(func() {
		if err := db.Exec("DELETE FROM sys_i18n WHERE item_key = ?", probeKey).Error; err != nil {
			t.Fatalf("清理探针词条失败：%v", err)
		}
	})

	res, err := i18n.ListKeysPage(ctx, i18n.KeyFilter{Keyword: probeKey, Limit: 10}, langs)
	if err != nil {
		t.Fatalf("聚合查询失败：%v", err)
	}
	if res.Total != 1 || len(res.Items) != 1 {
		t.Fatalf("按 key 聚合应命中 1 行，实际 total=%d items=%d", res.Total, len(res.Items))
	}
	row := res.Items[0]
	if len(row.Cells) != len(langs) {
		t.Fatalf("语言单元数应等于语言列数：got %d want %d", len(row.Cells), len(langs))
	}
	if row.Cells[0].Missing || row.Cells[0].Value != "探针" {
		t.Fatalf("zh-CN 单元应有译文且不缺译：%+v", row.Cells[0])
	}
	if !row.Cells[1].Missing || row.Cells[1].Value != "" {
		t.Fatalf("en-US 单元应标记缺译且无译文：%+v", row.Cells[1])
	}

	miss, err := i18n.ListKeysPage(ctx, i18n.KeyFilter{MissingLang: lang.LangEnUS, Limit: 500}, langs)
	if err != nil {
		t.Fatalf("缺译筛选失败：%v", err)
	}
	if !containsKey(miss.Items, probeKey) {
		t.Fatalf("缺译筛选应命中只有中文的 key %q", probeKey)
	}
	if containsKey(miss.Items, "lngTitle") {
		t.Fatalf("双语齐全的 key 不应出现在缺译筛选里")
	}

	if err := i18n.UpdateEntry(ctx, i18n.Entry{Key: probeKey, Lang: lang.LangZhCN, Value: "改过的探针"}); err != nil {
		t.Fatalf("修改译文失败：%v", err)
	}
	customized, err := i18n.ListKeysPage(ctx, i18n.KeyFilter{Customized: true, Limit: 50}, langs)
	if err != nil {
		t.Fatalf("仅看已改筛选失败：%v", err)
	}
	if !containsKey(customized.Items, probeKey) {
		t.Fatalf("运营改过译文的 key 应出现在「仅看已改」结果里")
	}
	if containsKey(customized.Items, "lngTitle") {
		t.Fatalf("未改过译文的种子 key 不应出现在「仅看已改」结果里")
	}

	page, err := i18n.ListKeysPage(ctx, i18n.KeyFilter{Page: 1, Limit: 5}, langs)
	if err != nil {
		t.Fatalf("分页查询失败：%v", err)
	}
	if len(page.Items) != 5 {
		t.Fatalf("每页条数应为 5，实际 %d", len(page.Items))
	}
	if page.Total < 6000 {
		t.Fatalf("Total 应是 key 数（种子规模千级），实际 %d", page.Total)
	}
}

func containsKey(rows []i18n.KeyRow, key string) bool {
	for _, r := range rows {
		if r.Key == key {
			return true
		}
	}
	return false
}
