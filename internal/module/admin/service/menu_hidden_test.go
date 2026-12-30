package adminservice

import (
	admindto "go_wp/internal/module/admin/dto"
	"testing"

	adminmodel "go_wp/internal/module/admin/model"
)

// TestBuildAuthorizedTreeExcludesHiddenSubtree 钉住导航树的隐藏语义：
// 隐藏目录自身与其后代都不进导航，可见目录不受影响。
func TestBuildAuthorizedTreeExcludesHiddenSubtree(t *testing.T) {
	all := []adminmodel.MenuEntity{
		{ID: 1, Title: "我的", Type: adminmodel.MenuTypeDirectory, Status: adminmodel.MenuStatusEnabled, IsHidden: 1},
		{ID: 2, Title: "我的资料", ParentID: 1, Type: adminmodel.MenuTypeMenu, Path: "/admin/my/profile", Status: adminmodel.MenuStatusEnabled, Method: "GET"},
		{ID: 3, Title: "内容", Type: adminmodel.MenuTypeDirectory, Status: adminmodel.MenuStatusEnabled},
		{ID: 4, Title: "页面管理", ParentID: 3, Type: adminmodel.MenuTypeMenu, Path: "/admin/pages", Status: adminmodel.MenuStatusEnabled, Method: "GET"},
	}

	s := &Service{}
	s.SetResourceRoutes([]admindto.ResourceRoute{{Path: "/admin/my/profile", Method: "GET", Navigable: true}, {Path: "/admin/pages", Method: "GET", Navigable: true}})
	tree := s.buildAuthorizedTree(all, func(string, string) bool { return true })
	if len(tree) != 1 || tree[0].ID != 3 {
		t.Fatalf("隐藏目录应整棵排除，实际根节点：%+v", tree)
	}
	if len(tree[0].Children) != 1 || tree[0].Children[0].ID != 4 {
		t.Fatalf("可见目录的子项应保留，实际：%+v", tree[0].Children)
	}
}

func TestResourceRouteValidation(t *testing.T) {
	s := &Service{}
	s.SetResourceRoutes([]admindto.ResourceRoute{
		{Method: "GET", Path: "/admin/card", APIPath: "/api/write", APIMethod: "POST", Navigable: true},
		{Method: "POST", Path: "/api/write", APIPath: "/api/write", APIMethod: "POST"},
	})
	for _, route := range []string{"GET /api/write", "POST /unknown", "GET https://outside.test"} {
		if s.resolveResource(&adminmodel.MenuEntity{Type: adminmodel.MenuTypeMenu}, route) == nil {
			t.Errorf("不应接受 %q", route)
		}
	}
	for _, link := range []string{"//host", "/admin", "https://", "javascript:alert(1)", "https://x@y", "https://a\\b"} {
		if s.resolveResource(&adminmodel.MenuEntity{Type: adminmodel.MenuTypeExternal, ExternalURL: link}, "") == nil {
			t.Errorf("不应接受外链 %q", link)
		}
	}
	page := adminmodel.MenuEntity{ID: 2, ParentID: 1, Type: adminmodel.MenuTypeMenu, Status: 1}
	action := adminmodel.MenuEntity{ID: 3, ParentID: 1, Type: adminmodel.MenuTypeMenu, Status: 1}
	if s.resolveResource(&page, "GET /admin/card") != nil || page.APIMethod != "POST" || page.APIPath != "/api/write" || page.IsHidden != 0 {
		t.Fatal("页面应使用已注册的授权目标")
	}
	if s.resolveResource(&action, "POST /api/write") != nil || action.IsHidden != 1 {
		t.Fatal("操作资源应禁止导航")
	}
	rows := []adminmodel.MenuEntity{{ID: 1, Type: adminmodel.MenuTypeDirectory, Status: 1}, page, action, {ID: 4, Type: adminmodel.MenuTypeExternal, ExternalURL: "https://example.org", Status: 1}}
	denied := s.buildAuthorizedTree(rows, func(string, string) bool { return false })
	if len(denied) != 1 || denied[0].Path != "https://example.org" {
		t.Fatalf("未授权页面及空目录必须被完全剔除：%+v", denied)
	}
	allowed := s.buildAuthorizedTree(rows, func(p, m string) bool { return p == page.Path && m == page.Method })
	if len(allowed) != 2 || len(allowed[0].Children) != 1 || allowed[0].Children[0].ID != page.ID {
		t.Fatalf("授权后应仅出现可导航的页面：%+v", allowed)
	}
	s.SetResourceRoutes(nil)
	if got := s.buildAuthorizedTree(rows, func(string, string) bool { return true }); len(got) != 1 {
		t.Fatalf("失效路由不应输出：%+v", got)
	}
}

func TestBlankResourcesKeepTypeAndChildrenWithoutAuthorization(t *testing.T) {
	s := &Service{}
	rows := []adminmodel.MenuEntity{
		{ID: 1, Type: 2, Status: 1},
		{ID: 2, Type: 5, Status: 1, ParentID: 1},
		{ID: 3, Type: 5, Status: 1},
		{ID: 4, Type: 2, Status: 1, ParentID: 3},
		{ID: 5, Type: 5, Status: 1, IsHidden: 1},
		{ID: 6, Type: 2, Status: 0},
		{ID: 7, Type: 2, Status: 1, APIPath: "/protected", APIMethod: "POST"},
		{ID: 8, Type: 2, Status: 1, Method: "GET", Path: "/retired"},
		{ID: 9, Type: 1, Status: 1},
	}
	nodes := s.buildAuthorizedTree(rows, func(string, string) bool { t.Fatal("空目标或失效路由不应调用鉴权"); return false })
	if len(nodes) != 2 || nodes[0].Type != 2 || nodes[1].Type != 5 || len(nodes[0].Children) != 1 || len(nodes[1].Children) != 1 || nodes[0].Children[0].Type != 5 || nodes[1].Children[0].Type != 2 {
		t.Fatalf("空目标分组、占位或类型错误：%+v", nodes)
	}
	for _, n := range nodes {
		if !n.Placeholder || !n.Children[0].Placeholder || n.Grantable || n.Children[0].Grantable || n.Path != "" || n.Children[0].Path != "" {
			t.Fatalf("空白节点不可跳转或授权：%+v", n)
		}
	}
}

func TestResourceRouteSnapshotIsolation(t *testing.T) {
	s := &Service{}
	original := admindto.ResourceRoute{Method: "GET", Path: "/admin/item", APIPath: "/admin/data", APIMethod: "POST", Navigable: true}
	routes := []admindto.ResourceRoute{original}
	s.SetResourceRoutes(routes)
	routes[0].APIPath = "/other"
	copyOfRoutes := s.ResourceRoutes()
	copyOfRoutes[0].Navigable = false
	entity := &adminmodel.MenuEntity{Type: adminmodel.MenuTypeMenu}
	if err := s.resolveResource(entity, "GET /admin/item"); err != nil || entity.APIPath != original.APIPath || entity.IsHidden != 0 || s.ResourceRoutes()[0] != original {
		t.Fatalf("外部修改污染了路由快照或权限索引，得到 %+v，%v", entity, err)
	}
}
