package pipeline

import (
	"testing"

	"go_wp/pkg/l10n"
	"go_wp/pkg/publish"
)

// 菜单链接命中冻结路由时必须把被引用实体回传给调用方：
// 构建依赖靠这次回传登记，被引用页改 slug 后引用页才会自动待重建。
func TestLookupLocalizedMenuURLReportsRouteHit(t *testing.T) {
	rule := publish.LangURLRule{Separated: true, DefaultLang: "zh-CN", PrefixDefault: false, Codes: map[string]string{"zh-CN": "", "en-US": "en"}}
	langs := []string{"zh-CN", "en-US"}
	routes := publish.NewRouteMapSnapshot([]publish.RouteEntry{
		{EntityType: l10n.EntityPage, EntityID: "about", Lang: "zh-CN", Path: "/about"},
		{EntityType: l10n.EntityPage, EntityID: "about", Lang: "en-US", Path: "/en/about-us"},
	})

	localized, entry, hit := LookupLocalizedMenuURLWithBase(rule, langs, "en-US", "/about", routes, "")
	if !hit || entry.EntityID != "about" {
		t.Fatalf("命中冻结路由应回传实体，实际 hit=%v entry=%+v", hit, entry)
	}
	if localized != "/en/about-us" {
		t.Fatalf("应换成本地化 slug，实际 %q", localized)
	}

	if _, _, miss := LookupLocalizedMenuURLWithBase(rule, langs, "en-US", "/unknown", routes, ""); miss {
		t.Fatalf("未命中冻结路由时不应回传实体")
	}
}

// 适配器在链接本地化命中时回调 OnRouteHit，把命中转成构建依赖。
func TestNavigationAdapterReportsRouteHit(t *testing.T) {
	rule := publish.LangURLRule{Separated: true, DefaultLang: "zh-CN", PrefixDefault: false, Codes: map[string]string{"zh-CN": "", "en-US": "en"}}
	routes := publish.NewRouteMapSnapshot([]publish.RouteEntry{
		{EntityType: l10n.EntityPage, EntityID: "about", Lang: "zh-CN", Path: "/about"},
		{EntityType: l10n.EntityPage, EntityID: "about", Lang: "en-US", Path: "/en/about-us"},
	})
	var hits []publish.RouteEntry
	a := &NavigationAdapter{
		Lang: "en-US", Rule: &rule, SiteLangs: []string{"zh-CN", "en-US"}, Routes: routes,
		OnRouteHit: func(e publish.RouteEntry) { hits = append(hits, e) },
	}
	if got := a.localizeURL("p1", "/about"); got != "/en/about-us" {
		t.Fatalf("适配器应输出本地化路径，实际 %q", got)
	}
	if len(hits) != 1 || hits[0].EntityID != "about" {
		t.Fatalf("应回传一次命中，实际 %+v", hits)
	}
}
