package templates

import (
	productcontract "go_wp/internal/module/product/contract"
	projectcontract "go_wp/internal/module/project/contract"
	"go_wp/pkg/view"
	"golang.org/x/net/html"
	"strings"
	"testing"
)

func detailTemplatePageData(published bool) map[string]any {
	p := groupDProductRow()

	return groupDData(map[string]any{
		"Scope":   map[string]any{"ProjectID": "pr1", "Projects": groupDProjects()},
		"Product": p, "DetailPath": "/products/p-one",
		"canAccess": func(string, ...string) bool { return true },
		"Publication": &productcontract.DetailPublication{
			Available: true, Sites: []projectcontract.SiteResp{{ID: "site-b", Name: "乙站", Code: "B"}}, SiteID: "site-b", Online: published,
			Templates: []productcontract.DetailTemplateCandidateView{
				{ID: "tpl1", Name: "活动版式详情页", DraftVersion: 1},
				{ID: "tpl2", Name: "极简详情页", DraftVersion: 3},
			},
			Bound:             productcontract.BoundTemplateView{Exists: published, URLPath: "/products/p-one", Status: "active", TemplateID: "tpl1", RenderMode: "template"},
			DefaultTemplateID: "tpl1", TemplateName: "活动版式详情页",
		},
	})
}

func renderDetailTemplatePage(t *testing.T, published bool) (*html.Node, string) {
	t.Helper()
	out, err := render(t, groupDSet(t), "admin/product/product_detail_template", detailTemplatePageData(published), groupDRenderScope())
	if err != nil {
		t.Fatalf("详情模板页渲染失败: %v", err)
	}
	root, err := html.Parse(strings.NewReader(out))
	if err != nil {
		t.Fatalf("详情模板页输出无法解析为 HTML: %v", err)
	}
	return root, out
}

func detailTemplateWriteForms(root *html.Node) map[string]*html.Node {
	forms := map[string]*html.Node{}
	for _, n := range peAll(root, func(n *html.Node) bool {
		return peEl(n, "form") && peAttr(n, "method") == "post" && peAttr(n, "action") != ""
	}) {
		forms[peAttr(n, "action")] = n
	}
	return forms
}

func TestDetailTemplateWritesUseHTMLForms(t *testing.T) {
	root, out := renderDetailTemplatePage(t, true)
	forms := detailTemplateWriteForms(root)

	want := []string{
		"/api/product/detail-template/apply",
		"/api/product/detail-template/update-url",
	}
	for _, api := range want {
		f, ok := forms[api]
		if !ok {
			t.Fatalf("详情模板页缺少挂 %s 的写表单，实际端点数 %d", api, len(forms))
		}

		if !peHasAttr(f, "data-write") {
			t.Fatalf("%s 表单缺少 data-write 认领标记", api)
		}

		if !peHasAttr(f, "data-write-reload") {
			t.Fatalf("%s 表单缺少 data-write-reload —— 写成功后结论不会显示", api)
		}

		if n := len(peAll(f, func(m *html.Node) bool {
			return peEl(m, "input") && peAttr(m, "name") == "csrf_token"
		})); n != 1 {
			t.Fatalf("%s 公共表单应有一个 csrf_token，实际 %d", api, n)
		}

		btn := peAll(f, func(m *html.Node) bool { return peEl(m, "button") && peAttr(m, "type") == "submit" })
		if len(btn) != 1 {
			t.Fatalf("%s 表单应有 1 个提交按钮，实际 %d", api, len(btn))
		}
		if !peHasAttr(btn[0], "data-requires-js") || !peHasAttr(btn[0], "hidden") || !peHasAttr(btn[0], "disabled") {
			t.Fatalf("%s 的提交按钮缺少 data-requires-js/hidden/disabled 三者之一", api)
		}
		if n := len(peAll(f, func(m *html.Node) bool { return peHasAttr(m, "data-write-status") && peAttr(m, "role") == "status" })); n != 1 {
			t.Fatalf("%s 表单应有 1 个 data-write-status 结论行，实际 %d", api, n)
		}
	}

	if n := len(peAll(forms["/api/product/detail-template/update-url"], func(m *html.Node) bool {
		return peEl(m, "input") && peAttr(m, "type") == "checkbox" && peAttr(m, "name") == "withRedirect"
	})); n != 1 {
		t.Fatalf("改 URL 表单里应有 1 个 name=withRedirect 的复选框，实际 %d 个", n)
	}

	for _, gone := range []string{
		"/admin/products/template/apply",
		"/admin/products/template/url",
		"/admin/products/template/publish",
		"/admin/products/template/create",
	} {
		if strings.Contains(out, `action="`+gone+`"`) {
			t.Fatalf("页面仍在提交已下线的端点 %s", gone)
		}
	}

}

func TestDetailTemplateUnpublishedShowsPublishOnly(t *testing.T) {
	root, out := renderDetailTemplatePage(t, false)
	forms := detailTemplateWriteForms(root)

	if _, ok := forms["/api/product/detail-template/publish"]; !ok {
		t.Fatalf("未发布态缺少首次发布写表单，实际端点 %v", forms)
	}
	for _, absent := range []string{
		"/api/product/detail-template/apply",
		"/api/product/detail-template/update-url",
	} {
		if _, ok := forms[absent]; ok {
			t.Fatalf("未发布态不该渲染 %s 表单（此时还没有实例）", absent)
		}
	}
	if !strings.Contains(out, "发布详情页") {
		t.Fatal("未发布态应给出首次发布入口")
	}
}

func TestDetailTemplateRequiresSelectedSiteAndCapability(t *testing.T) {
	for _, tc := range []struct {
		name      string
		available bool
		site      string
		write     bool
	}{
		{"无站点", true, "", true}, {"能力未装配", false, "site-b", true}, {"只读", true, "site-b", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			data := detailTemplatePageData(true)
			pub := data["Publication"].(*productcontract.DetailPublication)
			pub.Available = tc.available
			pub.SiteID = tc.site
			data["canAccess"] = func(_ string, method ...string) bool { return len(method) == 0 || method[0] != "POST" || tc.write }
			if !tc.write {
				data["resource"] = func(string, string) *view.Resource { return nil }
			}
			out := assertGroupDPage(t, "product_detail_template", data, "detail-template-site")
			if strings.Contains(out, `action="/api/product/detail-template/`) {
				t.Fatal("不可写时不应输出发布表单")
			}
		})
	}
}
func TestDetailTemplateBindsEveryWriteToSelectedSite(t *testing.T) {
	for _, published := range []bool{true, false} {
		root, _ := renderDetailTemplatePage(t, published)
		for api, form := range detailTemplateWriteForms(root) {
			if !strings.HasPrefix(api, "/api/product/detail-template/") {
				continue
			}
			fields := peAll(form, func(n *html.Node) bool { return peAttr(n, "name") == "siteId" })
			if len(fields) != 1 || peAttr(fields[0], "value") != "site-b" {
				t.Fatalf("%s 未绑定目标站点", api)
			}
		}
	}
}
