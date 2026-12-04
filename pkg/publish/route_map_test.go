package publish

import "testing"

func TestRouteMapSnapshotNormalizesAndDigests(t *testing.T) {
	snap := NewRouteMapSnapshot([]RouteEntry{
		{EntityType: "page", EntityID: "p2", Lang: "en-US", Path: "/en/about"},
		{EntityType: "page", EntityID: "p1", Lang: "zh-CN", Path: "/about"},
		{EntityType: "page", EntityID: "p1", Lang: "en-US", Path: "/en/about-us"},
		{EntityType: "page", EntityID: "p1", Lang: "en-US", Path: "/en/dup"},
		{EntityType: "", EntityID: "p3", Lang: "en-US", Path: "/broken"},
	})
	if snap.Len() != 3 {
		t.Fatalf("条目数应为 3（空实体被丢、同键保留先到），实际 %d", snap.Len())
	}
	if snap.Entries[0].EntityID != "p1" || snap.Entries[0].Lang != "en-US" {
		t.Fatalf("条目应按 实体 → 语种 排序，实际首条 %+v", snap.Entries[0])
	}
	if got, ok := snap.Path("page", "p1", "en-US"); !ok || got != "/en/about-us" {
		t.Fatalf("冻结路径查询错误: %q ok=%v", got, ok)
	}
	if snap.Hash() == "" || snap.Hash() != snap.Digest {
		t.Fatalf("摘要应非空且与 Digest 一致: %q / %q", snap.Hash(), snap.Digest)
	}

	changed := snap.Add(RouteEntry{EntityType: "page", EntityID: "p1", Lang: "ja", Path: "/ja/about"})
	if changed.Len() != 4 || changed.Hash() == snap.Hash() {
		t.Fatalf("追加条目应改变摘要: len=%d hash same=%v", changed.Len(), changed.Hash() == snap.Hash())
	}
	if snap.Len() != 3 {
		t.Fatalf("Add 不应修改接收者，实际 %d", snap.Len())
	}

	same := NewRouteMapSnapshot([]RouteEntry{
		{EntityType: "page", EntityID: "p1", Lang: "zh-CN", Path: "/about"},
		{EntityType: "page", EntityID: "p1", Lang: "en-US", Path: "/en/about-us"},
		{EntityType: "page", EntityID: "p2", Lang: "en-US", Path: "/en/about"},
	})
	if same.Hash() != snap.Hash() {
		t.Fatalf("同一输入（顺序不同）应得到相同摘要: %q vs %q", same.Hash(), snap.Hash())
	}
	if diff := len(same.Paths()); diff != 3 {
		t.Fatalf("Paths 应去重: %d", diff)
	}
}

func TestRouteMapSnapshotOfEntityAndClone(t *testing.T) {
	snap := NewRouteMapSnapshot([]RouteEntry{
		{EntityType: "product", EntityID: "x1", Lang: "zh-CN", Path: "/p/x"},
		{EntityType: "product", EntityID: "x1", Lang: "en-US", Path: "/en/p/x"},
		{EntityType: "page", EntityID: "x1", Lang: "en-US", Path: "/en/about"},
	})
	rows := snap.OfEntity("product", "x1")
	if len(rows) != 2 || rows[0].Lang != "en-US" || rows[1].Lang != "zh-CN" {
		t.Fatalf("OfEntity 应按语种排序返回两条: %+v", rows)
	}
	cloned := snap.Clone()
	cloned.Entries[0].Path = "/mutated"
	if snap.Entries[0].Path == "/mutated" {
		t.Fatal("Clone 必须深拷贝条目")
	}
}

func TestPublicationPlanCarriesRouteMap(t *testing.T) {
	plan := PublicationPlan{
		SiteLangs:   []string{"zh-CN", "en-US"},
		DefaultLang: "zh-CN",
		Routes: NewRouteMapSnapshot([]RouteEntry{
			{EntityType: "page", EntityID: "p1", Lang: "en-US", Path: "/en/about"},
		}),
	}
	norm := plan.Normalize()
	if norm.Routes == nil || norm.Routes.Len() != 1 {
		t.Fatalf("Normalize 应保留路径快照: %+v", norm.Routes)
	}
	if norm.Routes.Hash() == "" {
		t.Fatal("路径快照摘要不应为空")
	}
	if plan.Hash() == (PublicationPlan{SiteLangs: plan.SiteLangs, DefaultLang: plan.DefaultLang}).Hash() {
		t.Fatal("带路径快照的计划哈希应与不带的不同")
	}
}
func TestRouteMapSnapshotByPathReverseLookup(t *testing.T) {
	snap := NewRouteMapSnapshot([]RouteEntry{
		{EntityType: "page", EntityID: "p1", Lang: "zh-CN", Path: "/about"},
		{EntityType: "page", EntityID: "p1", Lang: "en-US", Path: "/en/about-us"},
	})
	entry, ok := snap.ByPath("/en/about-us")
	if !ok || entry.EntityID != "p1" || entry.Lang != "en-US" {
		t.Fatalf("按路径反查实体失败: %+v ok=%v", entry, ok)
	}
	if _, ok := snap.ByPath("/missing"); ok {
		t.Fatalf("未知路径不应命中")
	}
	if _, ok := snap.ByPath("  "); ok {
		t.Fatalf("空路径不应命中")
	}
}
