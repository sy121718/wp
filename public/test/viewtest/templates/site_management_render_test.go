package templates

import (
	projectdto "go_wp/internal/module/project/dto"
	pageview "go_wp/pkg/view"
	"regexp"
	"strings"
	"testing"
)

func TestSiteManagementPageAndWriteFragmentSharePanel(t *testing.T) {
	data := pageview.ViewMap(&projectdto.SiteManagePageResp{CanActivate: true, CanSetDefault: true, CanDeleteDraft: true,
		SelectedProjectID: "project-a",
		Sites: []projectdto.SiteResp{{
			ID: "site-a", ProjectID: "project-a", Name: "演示站", Status: "draft", DefaultLang: "zh-CN",
			CanActivate: true, CanSetDefault: true, CanDeleteDraft: true,
			Domains: []projectdto.SiteDomainResp{{SiteID: "site-a", ProjectID: "project-a", Domain: "store.example.com", CanVerify: true, VerifyToken: "dns-test"}},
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
			return writable && len(verb) == 1 && map[string]string{
				"/admin/sites/delete": "POST", "/api/sites/create": "POST", "/admin/sites/activate": "POST", "/admin/sites/default": "POST",
			}[path] == verb[0] || writable && path == "/api/sites/{id}" && len(verb) == 1 && verb[0] == "GET"
		}
		data["resource"] = func(u, m string) *pageview.Resource {
			if writable && (m == "GET" || m == "POST") {
				return &pageview.Resource{URL: u, Title: u}
			}
			return nil
		}
		full, fragment := renderSite(page), renderSite(panel)
		if strings.Count(full, "<h1") != 1 || !strings.Contains(full, ">站点管理</h1>") || !strings.Contains(full, fragment) {
			t.Fatal("整页必须只显示一个标题，并复用写响应的站点区域")
		}
		if !strings.HasPrefix(fragment, `<div class="stack" id="sites-page"`) || strings.Count(fragment, `id="sites-page"`) != 1 || strings.Contains(fragment, "<h1") {
			t.Fatal("局部响应必须只有站点区域，不得带整页壳")
		}
		if !strings.Contains(fragment, ">演示站</strong>") || !strings.Contains(fragment, "store.example.com") {
			t.Fatal("站点和绑定域名应对可读成员可见")
		}
		if strings.Contains(fragment, `action="/admin/sites/create"`) || strings.Contains(fragment, `action="/admin/sites/domains/bind"`) {
			t.Fatal("列表页不应内嵌新建或绑定表单，应统一收进右侧抽屉")
		}
		forms := regexp.MustCompile(`(?s)<form\b[^>]*method="post" action="(/admin/sites[^\"]+)"[^>]*>.*?</form>`).FindAllStringSubmatch(fragment, -1)
		if !writable {
			if len(forms) != 0 || strings.Contains(fragment, "/admin/sites/new") || strings.Contains(fragment, "/admin/sites/domains") {
				t.Fatal("没有写权限时不得渲染任何站点写入口或抽屉按钮")
			}
			continue
		}
		if !strings.Contains(fragment, `data-drawer-src="/admin/sites/new?projectId=project-a"`) ||
			!strings.Contains(fragment, `data-drawer-src="/admin/sites/domains?projectId=project-a&amp;siteId=site-a"`) {
			t.Fatal("可写成员应能从列表页打开新建站点抽屉和域名管理抽屉")
		}
		if len(forms) != 3 {
			t.Fatalf("草稿站点列表行应有 3 个共享动作表单（启用/设为默认/删除），实际 %d", len(forms))
		}
		for _, form := range forms {
			if !strings.Contains(form[0], `data-write-target="#sites-page" data-write-swap="outerHTML"`) ||
				!strings.Contains(form[0], `name="projectId" value="project-a"`) ||
				!strings.Contains(fragment, `form="site-`+strings.TrimPrefix(form[1], "/admin/sites/")+`" name="siteId" value="site-a"`) {
				t.Fatalf("站点行内操作未指向当前区域、工程或站点：%s", form[1])
			}
		}
	}

	// 验证两个抽屉模板可独立渲染且包含完整写表单。
	newDrawer := renderSite("admin/project/drawers/site_new.html")
	if !strings.Contains(newDrawer, `action="/admin/sites/create"`) || !strings.Contains(newDrawer, `name="primaryDomain"`) {
		t.Fatal("新建站点抽屉缺少提交入口或主域名字段")
	}
	site := data["Sites"].([]projectdto.SiteResp)[0]
	site.EnabledLangs = []string{"zh-CN", "en-US"}
	editData := pageview.ViewMap(&site)
	for _, writable := range []bool{false, true} {
		canAccess := func(path string, verb ...string) bool {
			return len(verb) == 1 && (path == "/api/sites/{id}" && verb[0] == "GET" ||
				writable && path == "/admin/sites/update" && verb[0] == "POST")
		}
		data["canAccess"] = canAccess
		data["resource"] = func(u, m string) *pageview.Resource {
			if m == "GET" && (writable && strings.HasPrefix(u, "/admin/sites/edit?") || strings.HasPrefix(u, "/admin/sites/domains?")) {
				return &pageview.Resource{URL: u, Title: u}
			}
			return nil
		}
		fragment := renderSite(panel)
		if strings.Contains(fragment, `data-drawer-src="/admin/sites/edit?`) != writable ||
			!strings.Contains(fragment, `data-drawer-src="/admin/sites/domains?`) {
			t.Fatalf("写权限 %v 时编辑和查看域名入口应分别授权", writable)
		}

		editData["canAccess"] = canAccess
		editOut, err := render(t, set, "admin/project/drawers/site_edit.html", editData)
		if err != nil {
			t.Fatal(err)
		}
		for _, want := range []string{"data-drawer-fragment", `action="/admin/sites/update"`, `name="siteDesc"`, `name="name"`, `value="演示站"`, `value="zh-CN,en-US"`} {
			if !strings.Contains(editOut, want) {
				t.Fatalf("编辑站点抽屉缺少 %q", want)
			}
		}
		if strings.Contains(editOut, `type="submit"`) != writable {
			t.Fatalf("站点保存按钮应由实际 POST 权限决定，写权限 %v", writable)
		}
	}
	domData := pageview.ViewMap(map[string]any{
		"Site":         data["Sites"].([]projectdto.SiteResp)[0],
		"CaddyBuiltIn": true,
		"canAccess": func(path string, method ...string) bool {
			return len(method) == 1 && map[string]string{"/admin/sites/domains/bind": "POST", "/admin/sites/domains/verify": "POST", "/admin/sites/domains/unbind": "POST"}[path] == method[0]
		},
	})
	domData["resource"] = postResources("/admin/sites/domains/check", "/admin/sites/domains/verify", "/admin/sites/domains/unbind")
	domOut, err := render(t, set, "admin/project/drawers/site_domains.html", domData)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(domOut, "data-drawer-fragment") {
		t.Fatal("域名管理抽屉根节点必须带 data-drawer-fragment")
	}
	for _, want := range []string{`action="/admin/sites/domains/bind"`, `action="/admin/sites/domains/check"`, `action="/admin/sites/domains/verify"`, `action="/admin/sites/domains/unbind"`, "store.example.com"} {
		if !strings.Contains(domOut, want) {
			t.Fatalf("域名管理抽屉缺少 %q", want)
		}
	}
	site = domData["Site"].(projectdto.SiteResp)
	site.Domains[0].CanVerify = false
	verified, err := render(t, set, "admin/project/drawers/site_domains.html", domData)
	if err != nil || strings.Contains(verified, `action="/admin/sites/domains/verify"`) || strings.Contains(verified, "dns-test") || !strings.Contains(verified, `action="/admin/sites/domains/check"`) {
		t.Fatalf("无需验证时应仅保留检测与管理动作 %v", err)
	}
	site.Domains[0].CanVerify = true
	domData["resource"] = postResources()
	denied, err := render(t, set, "admin/project/drawers/site_domains.html", domData)
	if err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{"check", "verify", "unbind"} {
		if strings.Contains(denied, "/admin/sites/domains/"+path) {
			t.Fatalf("缺少 %s 路由权限时不应提供操作", path)
		}
	}
}

func TestSiteDisableRequiresEligibilityAndPermission(t *testing.T) {
	data := pageview.ViewMap(&projectdto.SiteManagePageResp{CanDisable: true,
		SelectedProjectID: "p",
		Sites: []projectdto.SiteResp{
			{ID: "default", ProjectID: "p", Status: "active", IsDefault: true},
			{ID: "third", ProjectID: "p", CanDisable: true},
			{ID: "secondary", ProjectID: "p", Status: "active", CanDisable: true},
		},
	})
	data["resource"] = func(path, method string) *pageview.Resource {
		return &pageview.Resource{URL: path}
	}
	for _, allowed := range []bool{false, true} {
		data["canAccess"] = func(path string, method ...string) bool {
			return allowed && path == "/admin/sites/disable" && len(method) == 1 && method[0] == "POST"
		}
		out, err := render(t, groupDSet(t), "admin/project/components/sites_panel.html", data)
		if err != nil {
			t.Fatal(err)
		}
		forms := regexp.MustCompile(`(?s)<form\b[^>]*action="/admin/sites/disable".*?</form>`).FindAllString(out, -1)
		buttons := regexp.MustCompile(`form="site-disable" name="siteId" value="([^"]+)"`).FindAllStringSubmatch(out, -1)
		if !allowed && (len(forms) != 0 || len(buttons) != 0) || allowed && (len(forms) != 1 || len(buttons) != 2 || buttons[0][1] != "third" || buttons[1][1] != "secondary") {
			t.Fatalf("停用权限 %v，表单不符合站点资格：%v", allowed, forms)
		}
	}
}
