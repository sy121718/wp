package feature

import (
	"context"
	"strings"
	"testing"

	publish "go_wp/pkg/publish"
)

// TestProductArtifactRegistersI18nDependencies 验证商品页产物登记的是逐 key 词条依赖，
// 并且改词条只失效真正引用它的实例（后台文案 key 不触发任何重建）。
func TestProductArtifactRegistersI18nDependencies(t *testing.T) {
	f := newDetailFixture(t)
	if f == nil {
		return
	}
	ctx := context.Background()
	productID := f.createProduct(t, "译文依赖商品", "/i18n-dep", "译文依赖测试描述", 10, 20)
	inst := f.publish(t, productID, "/i18n-dep")

	keys := i18nDependencyKeys(t, f, inst.ID)
	if len(keys) == 0 {
		t.Fatalf("产物未登记任何 i18n 依赖 —— 改了词条不会重建商品页（静默失效）")
	}
	keyed := make([]string, 0, len(keys))
	for _, key := range keys {
		if !strings.HasPrefix(key, publish.I18nKeyDependencyPrefix) {
			continue
		}
		keyed = append(keyed, strings.TrimPrefix(key, publish.I18nKeyDependencyPrefix))
	}
	if len(keyed) == 0 {
		t.Fatalf("产物只登记了粗粒度依赖 %v —— 逐 key 依赖采集未生效（改一条后台文案会全站重建）", keys)
	}

	if err := f.pres.MarkStaleForI18nKeys(ctx, keyed[:1]); err != nil {
		t.Fatalf("按 key 失效失败: %v", err)
	}
	if !instanceStale(t, f, inst.ID) {
		t.Fatalf("命中依赖的词条 key %q 变更后实例未被标记待重建", keyed[0])
	}

	resetInstanceStale(t, f, inst.ID)
	if err := f.pres.MarkStaleForI18nKeys(ctx, []string{"zzNotReferenced"}); err != nil {
		t.Fatalf("未引用 key 的失效调用报错: %v", err)
	}
	if instanceStale(t, f, inst.ID) {
		t.Fatalf("未被引用的词条 key 不应触发任何实例重建")
	}

	resetInstanceStale(t, f, inst.ID)
	if err := f.pres.MarkStaleForI18nKeys(ctx, nil); err != nil {
		t.Fatalf("空 key 集合不应报错: %v", err)
	}
	if instanceStale(t, f, inst.ID) {
		t.Fatalf("空 key 集合不应失效任何实例")
	}
}

func i18nDependencyKeys(t *testing.T, f *detailFixture, instID string) []string {
	t.Helper()
	var keys []string
	if err := f.db.Table("presentation_dependencies").
		Where("presentation_id = ? AND dependency_kind = ?", instID, publish.DependencyKindI18N).
		Order("dependency_key ASC").
		Pluck("dependency_key", &keys).Error; err != nil {
		t.Fatalf("查询依赖表失败: %v", err)
	}
	return keys
}

func instanceStale(t *testing.T, f *detailFixture, instID string) bool {
	t.Helper()
	var stale bool
	if err := f.db.Table("presentation_instances").Select("stale").
		Where("id = ?", instID).Scan(&stale).Error; err != nil {
		t.Fatalf("读取 stale 失败: %v", err)
	}
	return stale
}

func resetInstanceStale(t *testing.T, f *detailFixture, instID string) {
	t.Helper()
	if err := f.db.Exec("UPDATE presentation_instances SET stale = false WHERE id = ?", instID).Error; err != nil {
		t.Fatalf("重置 stale 失败: %v", err)
	}
}
