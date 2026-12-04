package publish

import "testing"

func TestPrecheckRoutesReportsDuplicatesAndOccupancy(t *testing.T) {
	snap := NewRouteMapSnapshot([]RouteEntry{
		{EntityType: "page", EntityID: "p1", Lang: "zh-CN", Path: "/about"},
		{EntityType: "product", EntityID: "x1", Lang: "zh-CN", Path: "/about"},
		{EntityType: "page", EntityID: "p2", Lang: "en-US", Path: "/en/contact"},
		{EntityType: "page", EntityID: "p3", Lang: "en-US", Path: "/admin/secret"},
	})
	occupied := map[string]RouteOwner{
		"/en/contact": {EntityType: "page", EntityID: "p2"},
		"/about":      {EntityType: "page", EntityID: "p1"},
	}
	conflicts := PrecheckRoutes(snap, occupied, nil)
	kinds := map[string]int{}
	for _, c := range conflicts {
		kinds[c.Kind]++
	}
	if kinds[RouteConflictDuplicate] != 1 {
		t.Fatalf("应报 1 处同路径跨实体冲突，实际 %d（%+v）", kinds[RouteConflictDuplicate], conflicts)
	}
	if kinds[RouteConflictInvalid] != 1 {
		t.Fatalf("保留路径应被拦下，实际 %d（%+v）", kinds[RouteConflictInvalid], conflicts)
	}
	if kinds[RouteConflictOccupied] != 0 {
		t.Fatalf("自己占自己的路径不算冲突，实际 %d", kinds[RouteConflictOccupied])
	}

	conflicts = PrecheckRoutes(snap, map[string]RouteOwner{
		"/en/contact": {EntityType: "presentation", EntityID: "i1"},
	}, nil)
	if len(conflicts) != 3 {
		t.Fatalf("应报 duplicate + invalid + occupied 各 1，实际 %+v", conflicts)
	}
	occupiedKinds := map[string]bool{}
	for _, c := range conflicts {
		occupiedKinds[c.Kind] = true
	}
	if !occupiedKinds[RouteConflictOccupied] || !occupiedKinds[RouteConflictDuplicate] {
		t.Fatalf("占用与重复都应被报出: %+v", conflicts)
	}
}

func TestFindRedirectLoop(t *testing.T) {
	if got := FindRedirectLoop(nil); got != nil {
		t.Fatalf("空图不应有环: %v", got)
	}
	chain := []RedirectEdge{{From: "/a", To: "/b"}, {From: "/b", To: "/c"}}
	if got := FindRedirectLoop(chain); len(got) != 0 {
		t.Fatalf("链式重定向不是环: %v", got)
	}
	self := FindRedirectLoop([]RedirectEdge{{From: "/a", To: "/a"}})
	if len(self) != 1 || self[0] != "/a" {
		t.Fatalf("自环应被识别: %v", self)
	}
	loop := FindRedirectLoop([]RedirectEdge{
		{From: "/a", To: "/b"},
		{From: "/b", To: "/c"},
		{From: "/c", To: "/a"},
		{From: "/x", To: "/a"},
	})
	if len(loop) != 3 {
		t.Fatalf("三节点环应报 3 条路径，实际 %v", loop)
	}
	for _, p := range loop {
		if p == "/x" {
			t.Fatalf("仅指向环的入口不算环上节点: %v", loop)
		}
	}
}

func TestPrecheckRoutesFlagsRedirectLoopOnFrozenPath(t *testing.T) {
	snap := NewRouteMapSnapshot([]RouteEntry{
		{EntityType: "page", EntityID: "p1", Lang: "zh-CN", Path: "/about"},
	})
	conflicts := PrecheckRoutes(snap, nil, []RedirectEdge{
		{From: "/old", To: "/about"},
		{From: "/about", To: "/old"},
	})
	if len(conflicts) != 1 || conflicts[0].Kind != RouteConflictRedirectLoop || conflicts[0].Path != "/about" {
		t.Fatalf("路径落在重定向环内应被拦下: %+v", conflicts)
	}

	edges := RouteRedirectEdges(map[string]string{"/z": "/en/z", "/a": "/en/a"})
	if len(edges) != 2 || edges[0].From != "/a" {
		t.Fatalf("迁移边应按 from 排序: %+v", edges)
	}
}
