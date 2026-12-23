package templates

import (
	"regexp"
	"strings"
	"testing"

	jetpkg "go_wp/pkg/view/jet"
)

// navAriaCurrentTree 覆盖三处易错点：
//   - 同级菜单共享段前缀（/admin/orders 与 /admin/orders/overview）；
//   - 有子项的菜单项自身也能被精确访问（/admin/pages）；
//   - 菜单路径带查询串（/admin/pages?trash=1），无查询的当前路径不能误判成同一页。
//
// 顶层带子项的节点在侧栏里是 rail 按钮（不是链接），所以测试把待验证项放在
// 二级栏可见的 children 里 —— aria-current 只属于真正的链接。
func navAriaCurrentTree() []jetpkg.NavItem {
	return []jetpkg.NavItem{
		{ID: 1, Title: "运营", Children: []jetpkg.NavItem{
			{ID: 2, Title: "订单管理", Path: "/admin/orders"},
			{ID: 3, Title: "销售概览", Path: "/admin/orders/overview"},
		}},
		{ID: 4, Title: "内容", Children: []jetpkg.NavItem{
			{ID: 5, Title: "页面管理", Path: "/admin/pages", Children: []jetpkg.NavItem{
				{ID: 6, Title: "回收站", Path: "/admin/pages?trash=1"},
			}},
		}},
	}
}

func renderSidebarForPath(t *testing.T, current string) string {
	t.Helper()
	html, err := render(t, newAdminTestSet(), "admin/partials/sidebar", map[string]any{
		"NavItems":       navAriaCurrentTree(),
		"NavCurrentPath": current,
		"HasSubnav":      true,
		"SidebarPinned":  true,
		"lang":           "zh-CN",
	})
	if err != nil {
		t.Fatalf("渲染侧栏失败（%s）: %v", current, err)
	}
	return html
}

var (
	anchorRe      = regexp.MustCompile(`<a\b[^>]*>`)
	ariaCurrentRe = regexp.MustCompile(`aria-current="page"`)
	hrefRe        = regexp.MustCompile(`href="([^"]*)"`)
	classAttrRe   = regexp.MustCompile(`\bclass="([^"]*)"`)
)

// anchorsWithCurrent 返回带 aria-current 的链接及其 href。
func anchorsWithCurrent(html string) map[string]bool {
	out := map[string]bool{}
	for _, tag := range anchorRe.FindAllString(html, -1) {
		if !ariaCurrentRe.MatchString(tag) {
			continue
		}
		href := ""
		if m := hrefRe.FindStringSubmatch(tag); m != nil {
			href = m[1]
		}
		out[href] = true
	}
	return out
}

func TestNavAriaCurrentMarksOnlyExactPage(t *testing.T) {
	cases := []struct {
		name    string
		current string
		want    []string // 应带 aria-current 的 href
		notWant []string // 不得带 aria-current 的 href
	}{
		{
			name:    "精确页",
			current: "/admin/orders/overview",
			want:    []string{"/admin/orders/overview"},
			notWant: []string{"/admin/orders", "/admin/pages"},
		},
		{
			name:    "有子项的父项自身被访问",
			current: "/admin/pages",
			want:    []string{"/admin/pages"},
			notWant: []string{"/admin/orders", "/admin/orders/overview", "/admin/pages?trash=1"},
		},
		{
			name:    "未列在菜单里的子页不误标当前",
			current: "/admin/orders/new",
			want:    nil,
			notWant: []string{"/admin/orders", "/admin/orders/overview"},
		},
		{
			name:    "带查询串的菜单项不把无查询的当前路径当成同一页",
			current: "/admin/pages",
			want:    []string{"/admin/pages"},
			notWant: []string{"/admin/pages?trash=1"},
		},
		{
			name:    "尾部斜杠归一后仍算同一页",
			current: "/admin/orders/",
			want:    []string{"/admin/orders"},
			notWant: []string{"/admin/orders/overview"},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := anchorsWithCurrent(renderSidebarForPath(t, tc.current))
			for _, href := range tc.want {
				if !got[href] {
					t.Fatalf("当前路径 %s 应让 %s 带 aria-current=\"page\"，实际 %v", tc.current, href, got)
				}
			}
			for _, href := range tc.notWant {
				if got[href] {
					t.Fatalf("当前路径 %s 不应让 %s 带 aria-current（实际 %v）", tc.current, href, got)
				}
			}
			if len(tc.want) == 0 && len(got) != 0 {
				t.Fatalf("当前路径 %s 不应有任何 aria-current，实际 %v", tc.current, got)
			}
		})
	}
}

func TestNavAriaCurrentKeepsOwnerHighlight(t *testing.T) {
	// 子页 /admin/pages/new 不在菜单里：aria-current 不应出现，
	// 但父项 /admin/pages 仍按现有逻辑高亮并展开。
	html := renderSidebarForPath(t, "/admin/pages/new")
	if got := anchorsWithCurrent(html); len(got) != 0 {
		t.Fatalf("未列在菜单里的子页不应标当前页，实际 %v", got)
	}
	found := false
	for _, tag := range anchorRe.FindAllString(html, -1) {
		if !strings.Contains(tag, `href="/admin/pages"`) {
			continue
		}
		found = true
		if m := classAttrRe.FindStringSubmatch(tag); m == nil || !strings.Contains(m[1], "is-active") {
			t.Fatalf("父项 /admin/pages 应保留 is-active 高亮，实际标签 %s", tag)
		}
	}
	if !found {
		t.Fatal("侧栏里找不到 /admin/pages 链接")
	}
	if !strings.Contains(html, "tree-node has-children is-open") {
		t.Fatal("父栏目应仍处于展开态（is-open）")
	}
}

func TestNavExternalOnlyGroup(t *testing.T) {
	tree := []jetpkg.NavItem{{ID: 2, Title: "常用工具", Children: []jetpkg.NavItem{{ID: 3, Title: "资料库", Path: "https://docs.example.org", Icon: "warehouse"}}}}
	out, err := render(t, newAdminTestSet(), "admin/partials/sidebar", map[string]any{"NavItems": tree, "NavCurrentPath": "/admin", "lang": "zh-CN"})
	if err != nil {
		t.Fatal(err)
	}
	for _, v := range []string{`popovertarget="nav-links-2"`, `href="https://docs.example.org"`, `target="_blank" rel="noopener noreferrer"`, "资料库"} {
		if !strings.Contains(out, v) {
			t.Errorf("外链分组缺少 %s", v)
		}
	}
}
