package templates

import (
	"regexp"
	"strings"
	"testing"

	projectdto "go_wp/internal/module/project/dto"
	pageview "go_wp/pkg/view"
)

func TestSiteManagementPageAndWriteFragmentSharePanel(t *testing.T) {
	data := pageview.ViewMap(&projectdto.SiteManagePageResp{
		SelectedProjectID: "project-a",
		Sites: []projectdto.SiteResp{{
			ID: "site-a", ProjectID: "project-a", Name: "演示站", Status: "draft", DefaultLang: "zh-CN",
			Domains: []projectdto.SiteDomainResp{{SiteID: "site-a", ProjectID: "project-a", Domain: "store.example.com"}},
		}},
	})
	set := groupDSet(t)
	renderSite := func(tpl string) string {
		t.Helper()
		out, err := render(t, set, tpl, data)
		if err != nil {
			t.Fatal(err)
		}
		return strings.TrimSpace(out)
	}
	const page = "admin/project/sites.html"
	const panel = "admin/project/components/sites_panel.html"
	for _, writable := range []bool{false, true} {
		data["canAccess"] = func(path string, verb ...string) bool {
			return writable && path == "/api/project/update" && len(verb) == 1 && verb[0] == "POST"
		}
		full, fragment := renderSite(page), renderSite(panel)
		if strings.Count(full, "<h1") != 1 || !strings.Contains(full, ">站点管理</h1>") || !strings.Contains(full, fragment) {
			t.Fatal("整页必须只显示一个标题，并复用写响应的站点区域")
		}
		if !strings.HasPrefix(fragment, `<div class="ui-page" id="sites-page"`) || strings.Count(fragment, `id="sites-page"`) != 1 || strings.Contains(fragment, "<h1") {
			t.Fatal("局部响应必须只有站点区域，不得带整页壳")
		}
		if !strings.Contains(fragment, ">演示站</strong>") || !strings.Contains(fragment, "store.example.com") {
			t.Fatal("站点和绑定域名应对可读成员可见")
		}
		forms := regexp.MustCompile(`(?s)<form\b[^>]*hx-post="(/admin/sites[^\"]+)"[^>]*>.*?</form>`).FindAllStringSubmatch(fragment, -1)
		if !writable {
			if len(forms) != 0 {
				t.Fatal("没有写权限时不得渲染任何站点写入口")
			}
			continue
		}
		editable := 0
		for _, form := range forms {
			if !strings.Contains(form[0], `hx-target="#sites-page" hx-swap="outerHTML"`) ||
				!strings.Contains(form[0], `name="projectId" value="project-a"`) {
				t.Fatalf("站点操作未指向当前区域或工程：%s", form[1])
			}
			if form[1] == "/admin/sites/create" || form[1] == "/admin/sites/domains/bind" {
				editable++
				if strings.Count(form[0], "data-write-status") != 1 {
					t.Fatalf("输入表单必须有自己唯一的错误区：%s", form[1])
				}
			}
			if form[1] != "/admin/sites/create" && !strings.Contains(form[0], `name="siteId" value="site-a"`) {
				t.Fatalf("操作必须保留当前站点 ID：%s", form[1])
			}
		}
		if len(forms) != 7 || editable != 2 {
			t.Fatalf("草稿站点应有七个写入口，其中两个可编辑，实际 %d/%d", len(forms), editable)
		}
	}
}
