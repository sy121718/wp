package templates

import (
	"go_wp/pkg/i18n"
	pageview "go_wp/pkg/view"
	jet "go_wp/pkg/view/engine"
	viewjet "go_wp/pkg/view/jet"
	"os"
	"strings"
	"testing"
)

var groupFTemplates = []string{
	"admin/dashboard.html",
	"admin/login.html",
	"admin/system/administrators.html",
	"admin/system/roles.html",
	"admin/system/menus.html",

	"admin/system/i18n.html",
	"admin/system/i18n_form.html",
	"admin/masterdata/masterdata_changes.html",
	"admin/system/datarules.html",
	"admin/system/drawers/datarule_form.html",

	"admin/system/drawers/role_form.html",
	"admin/system/drawers/menu_form.html",
	"admin/system/components/datarule_config_editor.html",
}

func TestGroupFI18nTemplatesParse(t *testing.T) {
	loader := testTemplateLoader()
	set := jet.NewSet(loader, jet.WithTemplateNameExtensions([]string{"", ".html"}), viewjet.WithAdminSugar())
	injectGlobals(set)
	for _, name := range groupFTemplates {
		name := name
		t.Run(name, func(t *testing.T) {
			if _, err := set.GetTemplate(name); err != nil {
				t.Fatalf("模板解析失败：%v", err)
			}
		})
	}
}

func TestGroupFDashboardRenders(t *testing.T) {
	loader := testTemplateLoader()
	set := jet.NewSet(loader, jet.WithTemplateNameExtensions([]string{"", ".html"}), viewjet.WithAdminSugar())
	injectGlobals(set)

	base := map[string]any{
		"title": "仪表盘", "lang": "zh-CN", "langs": LanguageOptions("zh-CN"),
		"csrf_token": "tok", "HasSubnav": true, "SidebarPinned": true,
		"t": TranslateFunc("zh-CN"),

		"CanUseAI": true, "canAccess": func(string, ...string) bool { return true },
		"ProjectCount": 1, "PageTotal": 3, "PagePublished": 2, "PageDraft": 1, "PageStale": 1,
		"RecentPages": []map[string]any{{
			"ID": "p1", "Project": "官网", "Path": "/about", "Kind": "page",
			"Published": true, "Stale": true, "Version": 4, "UpdatedAt": "2026-09-18 09:00:00",
		}},
	}
	out, err := render(t, set, "admin/dashboard", base)
	if err != nil {
		t.Fatalf("仪表盘渲染失败: %v", err)
	}

	for _, want := range []string{
		"仪表盘", "经营概览", "全部会话", "发送", "停止", "思考力度",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("仪表盘缺少 %q（模板可能中途中断）", want)
		}
	}

	en := map[string]string{
		"dashTitle":       "Dashboard",
		"dashTabOverview": "Business overview",
	}
	enData := map[string]any{}
	for k, v := range base {
		enData[k] = v
	}
	enData["lang"] = "en-US"

	enData["title"] = "Dashboard"
	enData["t"] = func(key, fallback string) string {
		if v, ok := en[key]; ok {
			return v
		}
		return fallback
	}
	out, err = render(t, set, "admin/dashboard", enData)
	if err != nil {
		t.Fatalf("仪表盘英文渲染失败: %v", err)
	}
	for _, want := range []string{"Dashboard", "Business overview"} {
		if !strings.Contains(out, want) {
			t.Errorf("仪表盘英文渲染缺少 %q", want)
		}
	}

	if strings.Contains(out, "仪表盘") {
		t.Error("注入英文翻译后不应再出现中文标题")
	}
}

func TestGroupFRangeTranslatePath(t *testing.T) {
	loader := testTemplateLoader()
	set := jet.NewSet(loader, jet.WithTemplateNameExtensions([]string{"", ".html"}), viewjet.WithAdminSugar())
	injectGlobals(set)

	type adminRow struct {
		ID       int
		Username string
		Name     string
		Email    string
		Phone    string
		Status   int
	}
	shell := map[string]any{
		"lang": "zh-CN", "langs": LanguageOptions("zh-CN"), "csrf_token": "tok",
		"HasSubnav": true, "SidebarPinned": true, "t": TranslateFunc("zh-CN"),
	}
	admins := map[string]any{}
	for k, v := range shell {
		admins[k] = v
	}
	admins["title"] = "管理员列表"
	admins["Total"] = 2
	admins["canAccess"] = func(path string, method ...string) bool {
		switch path {
		case "/admin/administrators/create", "/admin/administrators/update",
			"/admin/administrators/new", "/admin/administrators/edit", "/admin/administrators/delete":
			return true
		default:
			return false
		}
	}
	admins["resource"] = func(u, m string) *pageview.Resource {
		if m == "GET" || m == "POST" {
			return &pageview.Resource{URL: u, Title: u}
		}
		return nil
	}
	admins["Rows"] = []adminRow{
		{ID: 1, Username: "admin", Name: "甲", Email: "a@example.com", Phone: "138", Status: 1},
		{ID: 2, Username: "editor01", Status: 3},
	}
	out, err := render(t, set, "admin/system/administrators", admins)
	if err != nil {
		t.Fatalf("管理员列表渲染失败: %v", err)
	}

	for _, want := range []string{
		"管理员", "新建管理员", "admin", "editor01",
		"启用", "封禁", "确认删除？",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("管理员列表缺少 %q（range 可能在 tr 取词处中断）", want)
		}
	}
	newPage, err := os.ReadFile("admin/system/drawers/administrator_new.html")
	if err != nil {
		t.Fatalf("读管理员新建页失败: %v", err)
	}
	editPage, err := os.ReadFile("admin/system/drawers/administrator_edit.html")
	if err != nil {
		t.Fatalf("读管理员编辑页失败: %v", err)
	}
	if !strings.Contains(string(newPage), "创建管理员") {
		t.Error("管理员新建页缺少「创建管理员」")
	}
	if !strings.Contains(string(editPage), "保存修改") {
		t.Error("管理员编辑页缺少「保存修改」")
	}
	if strings.Contains(out, "tr(") || strings.Contains(out, "{{") {
		t.Error("输出里残留模板语法字面量")
	}

	i18nData := map[string]any{}
	for k, v := range shell {
		i18nData[k] = v
	}
	i18nData["title"] = "文案词条"
	i18nData["canAccess"] = func(path string, method ...string) bool {
		return path == "/api/i18n/save"
	}
	i18nData["Keyword"] = ""
	i18nData["LangFilter"] = ""
	i18nData["CatFilter"] = ""
	i18nData["ScopeFilter"] = ""
	i18nData["MissingLang"] = ""
	i18nData["OnlyCustomized"] = false
	i18nData["Saved"] = ""
	i18nData["Errored"] = ""
	i18nData["Categories"] = []string{"ui", "shell"}
	i18nData["Langs"] = []string{"zh-CN", "en-US"}
	i18nData["Rows"] = []i18n.KeyRow{{
		FirstExistingLang: "zh-CN", Key: "siteGalleryPrev", Scope: "site_ui", Category: "ui", UpdateTime: "2026-09-14 10:00",
		Cells: []i18n.KeyCell{
			{Lang: "zh-CN", Value: "上一张"},
			{Lang: "en-US", Value: "Previous"},
		},
	}}
	out, err = render(t, set, "admin/system/i18n", i18nData, groupDRenderScope())
	if err != nil {
		t.Fatalf("词条页渲染失败: %v", err)
	}
	for _, want := range []string{
		"文案词条", "siteGalleryPrev", "Previous", "保存",
		`href="/admin/i18n/edit?`, `href="/admin/i18n/new"`,
	} {
		if !strings.Contains(out, want) {
			t.Errorf("词条页缺少 %q（range 可能在 tr 取词处中断）", want)
		}
	}
}
