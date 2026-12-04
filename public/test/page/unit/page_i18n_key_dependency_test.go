package unit

import (
	"context"
	"testing"

	"gorm.io/gorm"

	publish "go_wp/pkg/publish"
)

// 带整块跳转链接的容器会在构建期取词（cardopenlink），是最小可复现的逐 key 依赖来源。
const linkContainerDocument = `{"settings":{"layout":{"mode":"full"}},"root":[{"id":"c1","type":"core.container","props":{"linkUrl":"/about"}}]}`

// TestPageI18nKeyDependencyIsPrecise 验证逐 key 词条依赖：
// 取过词的页面只登记用到的 key，改别的 key（含后台文案）不触发重建；
// 没有逐 key 事实的页面保留整站粗粒度依赖，宁可多重建一次。
func TestPageI18nKeyDependencyIsPrecise(t *testing.T) {
	db, svc, _, projectID := newPageService(t)
	ctx := context.Background()

	linked := createPage(t, svc, projectID, "/linked", linkContainerDocument).ID
	plain := createPage(t, svc, projectID, "/plain-i18n", pageDocument).ID
	for _, id := range []string{linked, plain} {
		buildAndPublish(t, svc, id)
	}

	linkedKeys := pageI18nDependencyKeys(t, db, linked)
	if !containsDependencyKey(linkedKeys, publish.I18nKeyDependencyKey("cardopenlink")) {
		t.Fatalf("取过词的页面应登记 cardopenlink 的逐 key 依赖，实际 %v", linkedKeys)
	}
	if containsDependencyKey(linkedKeys, publish.I18NDependencyKey) {
		t.Fatalf("逐 key 依赖生效后不应再写整站粗粒度依赖，实际 %v", linkedKeys)
	}
	if len(pageI18nDependencyKeys(t, db, plain)) == 0 {
		t.Fatalf("页面产物应至少登记一条词条依赖（逐 key 或整站粗粒度）")
	}

	resetPageStale(t, db, linked, plain)
	if err := svc.MarkStaleForI18nKeys(ctx, []string{"zzUnused"}); err != nil {
		t.Fatalf("未引用 key 的失效调用报错: %v", err)
	}
	if pageStale(t, db, linked) || pageStale(t, db, plain) {
		t.Fatalf("未被任何页面引用的词条 key 不应触发重建")
	}

	resetPageStale(t, db, linked, plain)
	if err := svc.MarkStaleForI18nKeys(ctx, []string{"cardopenlink"}); err != nil {
		t.Fatalf("按 key 失效失败: %v", err)
	}
	if !pageStale(t, db, linked) {
		t.Fatalf("引用 cardopenlink 的页面应被标记待重建")
	}
	if pageStale(t, db, plain) {
		t.Fatalf("未引用 cardopenlink 的页面被误标记（全站失效退化）")
	}
}

func pageI18nDependencyKeys(t *testing.T, db *gorm.DB, pageID string) []string {
	t.Helper()
	var keys []string
	if err := db.Raw(`SELECT d.dependency_key FROM page_dependencies d JOIN pages p ON p.id = d.page_id
		WHERE d.page_id = ? AND d.dependency_kind = ?
		AND d.artifact_id IN (p.active_artifact_id, p.staged_artifact_id)
		ORDER BY d.dependency_key ASC`, pageID, publish.DepKindI18N).Scan(&keys).Error; err != nil {
		t.Fatalf("查询词条依赖失败: %v", err)
	}
	return keys
}

func containsDependencyKey(keys []string, want string) bool {
	for _, k := range keys {
		if k == want {
			return true
		}
	}
	return false
}

func resetPageStale(t *testing.T, db *gorm.DB, ids ...string) {
	t.Helper()
	if err := db.Exec("UPDATE pages SET stale = false WHERE id IN ?", ids).Error; err != nil {
		t.Fatalf("重置 stale 失败: %v", err)
	}
}
