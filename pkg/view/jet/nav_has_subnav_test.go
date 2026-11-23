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
