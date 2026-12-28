package templates

import (
	pagedto "go_wp/internal/module/page/dto"
	"strings"
	"testing"
)

// 新建页面（整页与抽屉）成功回执必须原地替换发起表单：
// 目标/交换方式来自共享壳的参数，不得声明自动关闭、整页刷新或成功导航；
// 失败时错误区在表单内，由 write-base 拦下交换以保留用户输入。
func assertPageCreateFormReplacesWithReceipt(t *testing.T, out, marker string) {
	t.Helper()
	start := strings.Index(out, marker)
	if start < 0 {
		t.Fatalf("缺少新建页面表单 %q：\n%s", marker, out)
	}
	end := strings.Index(out[start:], ">")
	if end < 0 {
		t.Fatalf("表单起始标签未闭合：\n%s", out[start:])
	}
	tag := out[start : start+end]
	for _, want := range []string{
		`action="/admin/pages/create"`,
		`data-write-target="this"`,
		`data-write-swap="outerHTML"`,
	} {
		if !strings.Contains(tag, want) {
			t.Errorf("表单 %q 缺少 %s：\n%s", marker, want, tag)
		}
	}
	for _, bad := range []string{
		"data-write-reload",
		"data-write-close",
		"data-write-next",
		"data-write-nav",
	} {
		if strings.Contains(tag, bad) {
			t.Errorf("表单 %q 不应声明 %s（成功回执只替换表单）：\n%s", marker, bad, tag)
		}
	}
	if strings.Count(tag, "action=") != 1 || strings.Contains(tag, "hx-post=") {
		t.Errorf("表单 %q 必须只声明一个写方法：\n%s", marker, tag)
	}
	form := out[start:]
	if closeIdx := strings.Index(form, "</form>"); closeIdx >= 0 {
		form = form[:closeIdx]
	}
	for _, want := range []string{
		`<div data-write-result></div>`,
		`data-write-status role="status" hidden`,
		`name="draftPath"`,
		`name="projectId"`,
	} {
		if !strings.Contains(form, want) {
			t.Errorf("表单 %q 缺少 %s（失败错误区必须落在表单内、输入字段必须存在）：\n%s", marker, want, form)
		}
	}
}

func TestPageNewFormReplacesWithReceipt(t *testing.T) {
	out := renderAdminPage(t, "page/page_new.html", groupDData(map[string]any{
		"Projects":        []map[string]any{{"ID": "pr-new", "Name": "官网"}},
		"SelectedProject": "pr-new",
		"Sites":           []map[string]any{{"ID": "site-1", "Name": "主站"}}, "SelectedSiteID": "site-1",
		"Blueprints": []map[string]any{{"ID": "bp-1", "Name": "首页蓝图"}},
	}))
	assertPageCreateFormReplacesWithReceipt(t, out, `<form data-write id="page-new-form"`)
}

func TestPageNewDrawerFormReplacesWithReceipt(t *testing.T) {
	out := renderAdminEmptyProbe(t, "admin/page/drawers/page_new.html", map[string]any{
		"Projects": []map[string]any{
			{"ID": "pr-new", "Name": "官网"},
			{"ID": "pr-other", "Name": "活动站"},
		},
		"SelectedProject": "pr-new",
		"Sites":           []map[string]any{{"ID": "site-1", "Name": "主站"}},
		"SelectedSiteID":  "site-1",
		"Blueprints":      []map[string]any{{"ID": "bp-1", "Name": "首页蓝图"}},
	})
	assertPageCreateFormReplacesWithReceipt(t, out, `<form data-drawer-fragment data-write id="page-new-drawer-form"`)
	if !strings.HasPrefix(strings.TrimSpace(out), "<form data-drawer-fragment") {
		t.Fatalf("抽屉片段根仍须是 data-drawer-fragment 表单：\n%s", out)
	}
}

func TestPageNewDrawerEmptyStates(t *testing.T) {
	for _, tc := range []struct {
		name, project, action string
	}{
		{"无工程", "", "创建工程"},
		{"无站点", "pr-new", `href="/admin/sites?projectId=pr-new"`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var projects []map[string]any
			if tc.project != "" {
				projects = append(projects, map[string]any{"ID": tc.project, "Name": "官网"})
			}
			out := renderAdminEmptyProbe(t, "admin/page/drawers/page_new.html", map[string]any{
				"Projects": projects, "SelectedProject": tc.project, "Sites": []map[string]any{},
				"canAccess": func(path string, method ...string) bool {
					return path == "/admin/projects/new" || strings.Split(path, "?")[0] == "/admin/sites"
				},
			})
			if !strings.HasPrefix(strings.TrimSpace(out), "<div data-drawer-fragment data-drawer-readonly") ||
				strings.Count(out, "data-drawer-fragment") != 1 || strings.Contains(out, "<form") || !strings.Contains(out, tc.action) {
				t.Fatalf("只读空态应保留下一步入口：%s", out)
			}
		})
	}
}

func TestPageCreatedReceiptLinksEditAndProjectList(t *testing.T) {
	out, err := render(t, groupDSet(t), "admin/page/components/page_created.html", groupDData(map[string]any{
		"Page": &pagedto.PageResp{ID: "pg-new-7f3a", ProjectID: "pr-9c2b", DraftPath: "/about"},
	}), groupDRenderScope())
	if err != nil {
		t.Fatalf("渲染 page_created 失败: %v", err)
	}
	for _, want := range []string{
		`role="status"`,
		`页面创建成功`,
		`/about`,
		`href="/workbench?id=pg-new-7f3a"`,
		`编辑刚建的页面`,
		`href="/admin/pages?project=pr-9c2b"`,
		`页面列表`,
	} {
		if !strings.Contains(out, want) {
			t.Errorf("成功回执缺少 %q：\n%s", want, out)
		}
	}
	for _, bad := range []string{"<form", "data-write-reload", "data-write-close", "data-write-next"} {
		if strings.Contains(out, bad) {
			t.Errorf("成功回执不应包含 %q（只呈现结论与工作链接）：\n%s", bad, out)
		}
	}
}
