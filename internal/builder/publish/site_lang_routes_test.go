package pipeline

import (
	"testing"

	"go_wp/pkg/l10n"
	"go_wp/pkg/publish"
)

func TestCanonicalPathOfUsesFrozenRoute(t *testing.T) {
	snap := publish.NewRouteMapSnapshot([]publish.RouteEntry{
		{EntityType: l10n.EntityProduct, EntityID: "p1", Lang: "en-US", Path: "/en/p/phone-15"},
	})
	ref := l10n.EntityRef{Type: l10n.EntityProduct, ID: "p1"}
	if got := CanonicalPathOf(snap, ref, "en-US", "/en/p/1"); got != "/en/p/phone-15" {
		t.Fatalf("canonical 必须用冻结路径，实际 %q", got)
	}
	if got := CanonicalPathOf(snap, ref, "zh-CN", "/p/1"); got != "/p/1" {
		t.Fatalf("未命中应用回退值，实际 %q", got)
	}
	if got := CanonicalPathOf(nil, ref, "en-US", "/en/p/1"); got != "/en/p/1" {
		t.Fatalf("无路由表应回退，实际 %q", got)
	}
}

func frozenRouteRule() publish.LangURLRule {
	return publish.NewLangURLRule(true, false, "zh-CN", map[string]string{"zh-CN": "zh", "en-US": "en"})
}

func TestSiteRouteEntriesPreferFrozenRoutes(t *testing.T) {
	rule := frozenRouteRule()
	snap := publish.NewRouteMapSnapshot([]publish.RouteEntry{
		{EntityType: l10n.EntityPage, EntityID: "p1", Lang: "zh-CN", Path: "/about"},
		{EntityType: l10n.EntityPage, EntityID: "p1", Lang: "en-US", Path: "/en/about-us"},
	})
	entries, err := siteRouteEntriesForEntity(rule, []string{"zh-CN", "en-US"}, "/about",
		snap, l10n.EntityRef{Type: l10n.EntityPage, ID: "p1"})
	if err != nil {
		t.Fatalf("解析路由失败: %v", err)
	}
	if len(entries) != 2 || entries[0].Path != "/about" || entries[1].Path != "/en/about-us" {
		t.Fatalf("语言链接必须用冻结的本地化路径: %+v", entries)
	}

	// 未命中快照（别的实体）时仍按规则拼路径，行为不变。
	fallback, err := siteRouteEntriesForEntity(rule, []string{"zh-CN", "en-US"}, "/about",
		snap, l10n.EntityRef{Type: l10n.EntityPage, ID: "other"})
	if err != nil {
		t.Fatalf("回退解析失败: %v", err)
	}
	if fallback[1].Path != "/en/about" {
		t.Fatalf("未命中快照应回退规则前缀: %+v", fallback)
	}
}

func TestLocalizeMenuURLWithRoutesUsesLocalizedSlug(t *testing.T) {
	rule := frozenRouteRule()
	snap := publish.NewRouteMapSnapshot([]publish.RouteEntry{
		{EntityType: l10n.EntityPage, EntityID: "p1", Lang: "zh-CN", Path: "/about"},
		{EntityType: l10n.EntityPage, EntityID: "p1", Lang: "en-US", Path: "/en/about-us"},
	})
	langs := []string{"zh-CN", "en-US"}

	if got, _, _ := LookupLocalizedMenuURLWithBase(rule, langs, "en-US", "/about", snap, ""); got != "/en/about-us" {
		t.Fatalf("站内链接应指向本地化 slug，实际 %q", got)
	}
	if got, _, _ := LookupLocalizedMenuURLWithBase(rule, langs, "zh-CN", "/en/about-us", snap, ""); got != "/about" {
		t.Fatalf("反向也应回到主语言路径，实际 %q", got)
	}
	// 快照里没有的外部路径按规则前缀处理。
	if got, _, _ := LookupLocalizedMenuURLWithBase(rule, langs, "en-US", "/pricing", snap, ""); got != "/en/pricing" {
		t.Fatalf("未命中路径应回退前缀规则，实际 %q", got)
	}
}
