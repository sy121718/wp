package jet

import "testing"

// TestNavHasSubnav 钉住二级栏的渲染条件：只有当前页所属一级分组有子菜单时才成立。
func TestNavHasSubnav(t *testing.T) {
	roots := []NavItem{
		{ID: 1, Title: "仪表盘", Path: "/admin"},
		{ID: 2, Title: "内容", Children: []NavItem{
			{ID: 3, Title: "页面管理", Path: "/admin/pages", Children: []NavItem{
				{ID: 4, Title: "回收站", Path: "/admin/pages?trash=1"},
			}},
			{ID: 5, Title: "文章", Path: "/admin/articles"},
		}},
	}

	cases := []struct {
		name    string
		current string
		want    bool
	}{
		{name: "一级直接链接页不渲染二级栏", current: "/admin", want: false},
		{name: "一级直接链接页带查询串也不渲染", current: "/admin?tab=1", want: false},
		{name: "目录分组内的页面渲染二级栏", current: "/admin/pages", want: true},
		{name: "深层子页按归属分组判断", current: "/admin/pages?trash=1", want: true},
		{name: "未列入菜单的路径没有归属分组", current: "/admin/unknown", want: false},
		{name: "空路径不渲染", current: "", want: false},
		{name: "空菜单不渲染", current: "/admin", want: false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			tree := roots
			if tc.name == "空菜单不渲染" {
				tree = nil
			}
			if got := NavHasSubnav(tree, tc.current); got != tc.want {
				t.Fatalf("NavHasSubnav(%q) = %v, want %v", tc.current, got, tc.want)
			}
		})
	}
}

func TestNavSubpageOwnerAndRootExactMatch(t *testing.T) {
	roots := []NavItem{
		{ID: 1, Title: "仪表盘", Path: "/admin"},
		{ID: 2, Title: "内容", Children: []NavItem{
			{ID: 3, Title: "页面管理", Path: "/admin/pages"},
			{ID: 4, Title: "站点设置", Path: "/admin/settings"},
			{ID: 5, Title: "主题管理", Path: "/admin/themes"},
		}},
		{ID: 6, Title: "商品", Children: []NavItem{
			{ID: 7, Title: "商品分类", Path: "/admin/product-categories"},
		}},
		{ID: 8, Title: "库存", Children: []NavItem{
			{ID: 9, Title: "仓库商品 SKU", Path: "/admin/inventory/skus"},
			{ID: 12, Title: "仓库设置", Path: "/admin/inventory/settings"},
		}},
		{ID: 10, Title: "营销", Children: []NavItem{
			{ID: 11, Title: "群发活动", Path: "/admin/mail/campaigns"},
		}},
		{ID: 13, Title: "流量", Children: []NavItem{
			{ID: 14, Title: "报告与机会", Path: "/admin/traffic/reports"},
		}},
		{ID: 15, Title: "管理", Children: []NavItem{
			{ID: 16, Title: "操作日志", Path: "/admin/system/audit-logs"},
		}},
	}

	cases := []struct {
		current   string
		wantOwner string
	}{
		{current: "/admin", wantOwner: "/admin"},
		{current: "/admin/unknown", wantOwner: ""},
		{current: "/admin/mail/campaign/42", wantOwner: "/admin/mail/campaigns"},
		{current: "/admin/mail/campaigns", wantOwner: "/admin/mail/campaigns"},
		{current: "/admin/mail-campaigns/assign-form?id=1", wantOwner: "/admin/mail/campaigns"},
		{current: "/admin/theme/3/edit", wantOwner: "/admin/themes"},
		{current: "/admin/themes/settings", wantOwner: "/admin/themes"},
		{current: "/admin/projects/new", wantOwner: "/admin/settings"},
		{current: "/admin/page-translation-misses", wantOwner: "/admin/pages"},
		{current: "/admin/publication/audit", wantOwner: "/admin/pages"},
		{current: "/admin/product-taxonomy", wantOwner: "/admin/product-categories"},
		{current: "/admin/inventory/adjust?sku=A1", wantOwner: "/admin/inventory/skus"},
		{current: "/admin/inventory/stock/detail", wantOwner: "/admin/inventory/skus"},
		{current: "/admin/inventory/cost-reval", wantOwner: "/admin/inventory/skus"},
		{current: "/admin/masterdata/changes", wantOwner: "/admin/system/audit-logs"},
		{current: "/admin/payments/webhooks", wantOwner: "/admin/system/audit-logs"},
		{current: "/admin/traffic/keywords", wantOwner: "/admin/traffic/reports"},
		{current: "/admin/inventory/reasons", wantOwner: "/admin/inventory/settings"},
	}

	for _, tc := range cases {
		if got := NavOwner(roots, tc.current); got != tc.wantOwner {
			t.Errorf("NavOwner(%q) = %q, want %q", tc.current, got, tc.wantOwner)
		}
	}
}

func TestNavFirstURLUsesOnlyInternalLinks(t *testing.T) {
	g := NavItem{Children: []NavItem{{Path: "//outside.test"}, {Path: "/\\outside.test"}, {Path: "https://outside.test"}, {Path: "javascript:void(0)"}}}
	if got := NavFirstURL(g); got != "" {
		t.Fatalf("外链分组不应生成站内入口 %q", got)
	}
	g.Children = append(g.Children, NavItem{Children: []NavItem{{Path: " /admin/pages?trash=1 "}}})
	if got := NavFirstURL(g); got != "/admin/pages?trash=1" {
		t.Fatalf("应保留子菜单查询条件 %q", got)
	}
}
