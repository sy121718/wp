package templates

import (
	"go_wp/pkg/utils"
	pageview "go_wp/pkg/view"
	jet "go_wp/pkg/view/engine"
	viewjet "go_wp/pkg/view/jet"
	"go_wp/pkg/web"
	"go_wp/public/test/support/htmltest"
	"strings"
	"testing"
	"time"
)

var siteStructureTemplates = []string{
	"admin/project/theme",
	"admin/project/theme_settings",
	"admin/page/pages",
	"admin/block/blocks",
	"admin/navigation/navigations",
	"admin/system/menus",
}

func siteStructureData() map[string]any {
	return map[string]any{
		"lang": "zh-CN", "title": "站点结构", "menu": "pages", "t": TranslateFunc("en-US"),
		"csrf_token": "tok",
	}
}

func TestSiteStructureTemplatesParse(t *testing.T) {
	loader := testTemplateLoader()
	set := jet.NewSet(loader, jet.WithTemplateNameExtensions([]string{"", ".html"}), viewjet.WithAdminSugar())
	injectGlobals(set)
	for _, name := range siteStructureTemplates {
		if _, err := set.GetTemplate(name); err != nil {
			t.Errorf("%s 模板解析失败: %v", name, err)
		}
	}
}

func useResourceRoutes(t *testing.T) {
	t.Helper()
	old, strict := viewjet.RoutePort()
	t.Cleanup(func() { viewjet.SetRoutePort(old, strict) })
	r := web.New(nil)
	for suffix, name := range map[string]string{"": "menus", "/new": "menusNew", "/edit": "menusEdit"} {
		r.GET("/admin/menus"+suffix, func(c *web.Ctx) {}).Name("admin.system." + name)
	}
	viewjet.SetRoutePort(r.URL, false)
}

func TestSiteStructureTemplatesRender(t *testing.T) {
	cases := []struct {
		name  string
		data  map[string]any
		wants []string
	}{
		{
			name: "admin/project/theme",
			data: map[string]any{
				"SelectedProject": "p1",
				"Projects":        []map[string]any{{"ID": "p1", "Name": "官网"}},

				"canAccess": func(string, ...string) bool { return true },
				"resource": func(u, m string) *pageview.Resource {
					if m == "GET" || m == "POST" {
						return &pageview.Resource{URL: u, Title: u}
					}
					return nil
				},

				"Err": map[string]any{"Key": "", "Fallback": ""},
				"Themes": []map[string]any{{
					"ID": "t1", "ProjectID": "p1", "Name": "春季促销版", "IsActive": false,
					"CreatedAt": "2026-01-01", "UpdatedAt": "2026-01-02",
				}},
			},
			// 多站点模型下主题已收敛为皮肤样板（不再提供激活/未激活切换，改为「用作本站外观」跳转站点页）；
			// 删除确认文案改为「确定删除皮肤「…」。
			wants: []string{"主题管理", "主题列表", "名称", "皮肤样板", "设置", "用作本站外观", "删除", "确定删除皮肤「"},
		},
		{
			name: "admin/project/theme_settings",
			data: map[string]any{
				"ThemeName": "春季促销版", "ProjectID": "p1", "ThemeID": "t1",
				"ThemeSettings": "{}",
				"canAccess": func(path string, method ...string) bool {
					return len(method) > 0 && method[0] == "POST" && (path == "/api/theme/update" || path == "/api/theme/create")
				},

				"Groups": []map[string]any{{
					"TitleKey": "", "TitleFallback": "颜色",
					"Fields": []map[string]any{
						{"Kind": "select", "LabelKey": "", "LabelFallback": "主色", "Name": "colors.primary", "Value": "",
							"Options": []map[string]any{{"Value": "#111111", "LabelKey": "", "LabelFallback": "深色", "Selected": true}}},
						{"Kind": "datalist", "LabelKey": "", "LabelFallback": "标题字体", "Name": "typography.heading.family", "Value": "",
							"Options": []map[string]any{{"Value": "Inter", "LabelKey": "", "LabelFallback": "Inter"}}},
						{"Kind": "color", "LabelKey": "", "LabelFallback": "背景色", "Name": "surface.bg", "Value": "", "Options": []map[string]any{}},
					},
				}},
				"HeaderTemplateOptions":       []map[string]any{{"ID": "st1", "Name": "站点页眉", "SuffixKey": "", "SuffixFallback": "", "Selected": true}},
				"FooterTemplateOptions":       []map[string]any{{"ID": "st2", "Name": "站点页脚", "SuffixKey": "", "SuffixFallback": "", "Selected": true}},
				"AnnouncementTemplateOptions": []map[string]any{{"ID": "st3", "Name": "公告条", "SuffixKey": "", "SuffixFallback": "", "Selected": true}},
				"HeaderTemplateID":            "st1", "FooterTemplateID": "st2", "AnnouncementTemplateID": "st3",
			},
			wants: []string{"主题设置：", "返回列表", "结构模板（页眉 / 页脚 / 公告条 / 弹窗）", "页眉模板", "页脚模板", "公告条模板", "保存并应用到该主题页面"},
		},
		{
			name: "admin/page/pages",
			data: map[string]any{
				"Projects":   []map[string]any{{"ID": "p1", "Name": "官网"}},
				"Blueprints": []map[string]any{{"ID": "b1", "Name": "落地页"}},

				"canAccess": func(string, ...string) bool { return true },
				"resource": func(u, m string) *pageview.Resource {
					if m == "GET" || m == "POST" {
						return &pageview.Resource{URL: u, Title: u}
					}
					return nil
				},
				"Pages": []map[string]any{{
					"ID": "pg1", "DraftPath": "/about", "Kind": "page", "Active": true, "LivePath": "/site/about/",
					"Stale": true, "Staged": false, "Version": 3, "UpdatedAt": utils.NewJSONTime(time.Date(2026, 1, 2, 0, 0, 0, 0, time.Local)),
				}},
			},

			wants: []string{"新建页面", "页面列表", "已发布", "有更新未发布", "编辑", "打开页面", "多语言", `href="/site/about/"`},
		},
		{
			name: "admin/block/blocks",
			data: map[string]any{
				"SelectedProject": "p1",
				"Projects":        []map[string]any{{"ID": "p1", "Name": "官网"}},
				"canAccess":       func(string, ...string) bool { return true },
				"resource": func(path, method string) *pageview.Resource {
					return &pageview.Resource{URL: path, Title: "区块"}
				},

				"Headers": []map[string]any{{
					"ID": "b1", "Name": "站点页眉", "Kind": "header", "ReuseMode": "global",
					"UpdatedAt": utils.NewJSONTime(time.Date(2026, 1, 2, 15, 4, 0, 0, time.Local)),
					"RefCount":  int64(1),
				}},
				"Footers": []map[string]any{{
					"ID": "b2", "Name": "站点页脚", "Kind": "footer", "ReuseMode": "global",
					"UpdatedAt": utils.NewJSONTime(time.Date(2026, 1, 2, 15, 4, 0, 0, time.Local)),
					"RefCount":  int64(0),
				}},
				"Blocks": []map[string]any{{
					"ID": "b3", "Name": "商品卡", "Kind": "block", "ReuseMode": "template",
					"UpdatedAt": utils.NewJSONTime(time.Date(2026, 1, 2, 15, 4, 0, 0, time.Local)),
					"RefCount":  int64(-1),
				}, {

					"ID": "b4", "Name": "公告条", "Kind": "announcement", "ReuseMode": "global",
					"UpdatedAt": utils.NewJSONTime(time.Date(2026, 1, 2, 15, 4, 0, 0, time.Local)),
					"RefCount":  int64(-1),
				}},
			},

			wants: []string{
				"全局块", "新建并编辑", "页眉", "页脚", "类型", "复用方式", "确定删除块「",
				"站点页眉 页眉 引用 1 个页面引用",
				"站点页脚 页脚 引用 未被页面引用",
				"商品卡 区块 复制 —",
				"公告条 公告栏 引用 未知",
			},
		},
		{
			name: "admin/navigation/navigations",
			data: map[string]any{
				"SelectedProject": "p1", "Kind": "header",
				"resource":      postResources("/api/navigation/delete"),
				"canAccess":     func(string, ...string) bool { return true },
				"Projects":      []map[string]any{{"ID": "p1", "Name": "官网"}},
				"ParentOptions": []map[string]any{{"ID": "n1", "Title": "商品"}},
				"SourceGroups": []map[string]any{{
					"Title": "页面", "Type": "page",
					"Items": []map[string]any{{"ID": "s1", "Label": "关于我们", "URL": ""}},
				}},
				"Rows": []map[string]any{{
					"ID": "n1", "Title": "关于我们", "Path": "/about", "Target": "self",
					"TargetLabel": "当前窗口", "Indent": "0px", "Depth": 0, "First": true, "Last": true,
				}},
			},

			wants: []string{"导航菜单", "页眉导航", "添加菜单项", "当前窗口", "菜单结构", "菜单项", "打开方式", "编辑", `href="/admin/navigations/edit`, "确定删除「"},
		},
		{
			name: "admin/system/menus",
			data: map[string]any{

				"Rows": []map[string]any{
					{
						"ID": "m1", "ParentID": "0", "Title": "内容管理", "Path": "/admin/pages",
						"Remark": "站点结构", "Icon": "folder", "Type": 1, "Status": 1,
						"SortOrder": 1, "Indent": "", "Method": "GET",
						"Depth": 0, "HasChildren": true, "Hidden": false, "Expanded": false, "Matched": false,
					},
					{
						"ID": "m2", "ParentID": "m1", "Title": "页面管理", "Path": "/admin/pages/list",
						"Remark": "", "Icon": "", "Type": 2, "Status": 1,
						"SortOrder": 2, "Indent": "", "Method": "GET",
						"Depth": 1, "HasChildren": false, "Hidden": true, "Expanded": false, "Matched": false,
					},
				},
				"Parents": []map[string]any{{"ID": "m0", "Title": "根", "Type": 1, "Indent": ""}},
				"canAccess": func(path string, method ...string) bool {
					switch path {
					case "/admin/menus/create", "/admin/menus/update", "/admin/menus/delete",
						"/admin/menus/new", "/admin/menus/edit":
						return true
					default:
						return false
					}
				},
				"resource": func(u, m string) *pageview.Resource {
					if m == "GET" && (u == "/admin/menus/new" || strings.HasPrefix(u, "/admin/menus/edit")) {
						return &pageview.Resource{URL: u, Title: "资源"}
					}
					if m == "POST" && u == "/admin/menus/delete" {
						return &pageview.Resource{URL: u, Title: "删除资源"}
					}
					return nil
				},
			},

			wants: []string{"资源管理", "新建资源", "筛选：", "图标", "标题", "类型", "导航", "路径", "状态", "排序", "备注", "操作", "目录", "启用", "确认删除？", "data-drawer-src=\"/admin/menus/edit?id="},
		},
		{
			name: "admin/project/settings.html",
			data: map[string]any{
				"Projects":                  []map[string]any{{"ID": "p1", "Name": "官网"}},
				"Selected":                  "p1",
				"canAccess":                 func(path string, method ...string) bool { return path == "/api/project/create" },
				"Name":                      "官网",
				"SiteName":                  "官网",
				"SiteDesc":                  "",
				"ContactEmail":              "",
				"IndexNowKey":               "",
				"GA4MeasurementID":          "",
				"SearchConsoleVerification": "",
				"NotFoundHTML":              "",
				"URLPatterns":               []map[string]any{},
				"ShippingBaseFeeYuan":       "",
				"ShippingFreeThresholdYuan": "",
				"Locales":                   []map[string]any{},
				"LangURLOffWarning":         false,
			},
			wants: []string{"新建站点工程", `href="/admin/projects/new"`, "工程设置"},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if tc.name == "admin/system/menus" {
				useResourceRoutes(t)
			}
			data := siteStructureData()
			for k, v := range tc.data {
				data[k] = v
			}
			loader := testTemplateLoader()
			set := jet.NewSet(loader, jet.WithTemplateNameExtensions([]string{"", ".html"}), viewjet.WithAdminSugar())
			injectGlobals(set)
			out, err := render(t, set, tc.name, data, groupDRenderScope())
			if err != nil {
				t.Fatalf("%s 渲染失败: %v", tc.name, err)
			}
			if tc.name == "admin/project/theme" {
				if !strings.Contains(htmltest.PostForm(t, out, "/admin/themes/delete?project=p1"), `data-write-target="result"`) {
					t.Error("主题删除缺少结果区")
				}
			}
			for _, want := range tc.wants {
				if !strings.Contains(out, want) {
					t.Errorf("%s 渲染输出缺少 %q（模板可能中途中断或取词写错）", tc.name, want)
				}
			}
			if strings.Contains(out, "{{") {
				t.Errorf("%s 输出里残留模板语法字面量", tc.name)
			}
			if !strings.Contains(out, "</html>") {
				t.Errorf("%s 未渲染到布局尾部（渲染在中途中断）", tc.name)
			}
		})
	}
}

func TestPageDraftPreviewAndPublishedLinks(t *testing.T) {
	set := jet.NewSet(testTemplateLoader(), jet.WithTemplateNameExtensions([]string{"", ".html"}), viewjet.WithAdminSugar())
	injectGlobals(set)
	for _, test := range []struct {
		name, template, lang, active, preview, live string
		canPreview                                  bool
	}{
		{"已发布可看两种版本", "pages", "", "/shop", "/workbench/preview?id=pg1", "/shop", true},
		{"筛选语言预览与线上地址一致", "pages", "en-US", "/shop", "/workbench/preview?id=pg1&amp;lang=en-US", "/en/shop", true},
		{"该语种未发布只显示预览", "pages", "fr-FR", "/shop", "/workbench/preview?id=pg1&amp;lang=fr-FR", "", true},
		{"只读列表没有草稿入口", "pages", "", "/shop", "", "/shop", false},
		{"已发布详情可看两种版本", "page_detail", "", "/shop", "/workbench/preview?id=pg1", "/shop", true},
		{"只读详情不展示草稿", "page_detail", "", "", "", "", false},
		{"未发布详情只显示预览", "page_detail", "", "", "/workbench/preview?id=pg1", "", true},
	} {
		t.Run(test.name, func(t *testing.T) {
			data := siteStructureData()
			row := map[string]any{
				"ID": "pg1", "ProjectID": "p1", "ProjectName": "测试项目", "DraftPath": "/draft-shop", "Kind": "page",
				"Stale": false, "Staged": false, "Publications": []map[string]any{}, "LangStates": []map[string]any{},
				"Active": test.active != "", "ActivePath": test.active, "Version": 2,
				"UpdatedAt": utils.NewJSONTime(time.Now()),
			}
			if test.active != "" {
				row["Publications"] = []map[string]any{{"Lang": "en-US", "ActivePath": "/en/shop"}}
			}
			if test.template == "pages" {
				row["LivePath"] = test.live
				data["Pages"] = []map[string]any{row}
				data["SelectedLang"] = test.lang
			} else {
				for key, value := range row {
					data[key] = value
				}
			}
			data["canAccess"] = func(path string, method ...string) bool {
				if path == "/workbench/preview?id=pg1" && len(method) == 1 && method[0] == "GET" {
					return test.canPreview
				}
				return path == "/admin/pages/form-inbox" || (test.canPreview && path == "/api/page/draft/save" && len(method) == 1 && method[0] == "POST")
			}
			out, err := render(t, set, "admin/page/"+test.template, data, groupDRenderScope())
			if err != nil {
				t.Fatal(err)
			}
			if test.preview != "" {
				if !strings.Contains(out, `href="`+test.preview+`"`) || !strings.Contains(out, ">预览</a>") {
					t.Errorf("缺少草稿预览 %q", test.preview)
				}
			}
			if strings.Contains(out, "/workbench/preview?") != test.canPreview || strings.Contains(out, "editor=1") {
				t.Error("独立预览权限或编辑模式错误")
			}
			if strings.Contains(out, ">打开页面</a>") != (test.live != "") || (test.live != "" && !strings.Contains(out, `href="`+test.live+`"`)) {
				t.Errorf("正式页面入口不符，应为 %q", test.live)
			}
		})
	}
}
