package feature

import (
	"context"
	projectdto "go_wp/internal/module/project/dto"
	projectenums "go_wp/internal/module/project/enums"
	projecthttp "go_wp/internal/module/project/inbound/http"
	projectservice "go_wp/internal/module/project/service"
	"go_wp/internal/templates"
	pageview "go_wp/pkg/view"
	text "go_wp/pkg/view/jet"
	"go_wp/public/test/support"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"go_wp/pkg/web"
	"golang.org/x/net/html"
	"gorm.io/gorm"
)

func newSiteLocalesEnv(t *testing.T) (*web.Router, *projectservice.Service, string, *gorm.DB) {
	t.Helper()
	db := support.NewMigratedPGTestDB(t)
	projects := projectservice.NewService(db)
	project, err := projects.Create(context.Background(), &projectdto.CreateReq{Name: "语言测试站点"})
	if err != nil {
		t.Fatalf("创建测试工程失败: %v", err)
	}
	handle := projecthttp.NewSiteSettingsAdminHandle(projects, nil, nil)
	router := web.New(nil)
	router.SetRenderer(templates.NewJetHTMLRender("../../../../internal/templates", true))
	pageview.InstallOnRouter(router)
	// 与生产装配一致：请求级取词作用域与统一成功出口由应用装一次。
	router.Use(pageview.FailureMiddleware(pageview.RenderFailure))
	router.Use(pageview.UseSuccess(pageview.NewSuccessWriter()))
	router.Use(func(c *web.Ctx) { text.AttachScope(c); c.Next() })
	router.GET("/admin/settings", handle.SiteSettings)
	router.Fragment().POST("/admin/settings/locales/rows", handle.LocaleRowsFragment)
	router.SuccessFragment().POST("/admin/settings/locales/save", pageview.Slot("admin/project/settings.html", pageview.RenderPage), handle.SaveSiteLocales).OnSuccess(projectenums.SiteLocalesSaved, "语言清单已保存。")
	if err := router.Group("/admin/settings").BindViews(); err != nil {
		t.Fatal(err)
	}
	return router, projects, project.ID, db
}

func postForm(t *testing.T, router *web.Router, path string, form url.Values) *httptest.ResponseRecorder {
	t.Helper()
	recorder := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, path, strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	router.ServeHTTP(recorder, req)
	return recorder
}

func localeLangs(t *testing.T, svc *projectservice.Service, projectID string) []projectdto.LocaleResp {
	t.Helper()
	rows, err := svc.ListLocales(context.Background(), projectID)
	if err != nil {
		t.Fatalf("读取语言清单失败: %v", err)
	}
	return rows
}

func TestSiteSettingsRendersLocaleGroup(t *testing.T) {
	pageview.SetAdminPort(pageview.AdminPort{CanAccess: func(_ *web.Ctx, path, method string) bool {
		return path == "/api/project/update" && method == http.MethodPost
	}})
	t.Cleanup(func() { pageview.SetAdminPort(pageview.AdminPort{}) })
	router, projects, projectID, _ := newSiteLocalesEnv(t)
	ctx := context.Background()
	if _, err := projects.SaveLocales(ctx, &projectdto.LocalesSaveReq{
		ProjectID: projectID,
		Locales:   []projectdto.LocaleItem{{Lang: "zh-CN", IsDefault: true}, {Lang: "en-US"}},
	}); err != nil {
		t.Fatalf("初始化语言清单失败: %v", err)
	}

	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/admin/settings?project="+projectID, nil))
	if recorder.Code != http.StatusOK {
		t.Fatalf("GET /admin/settings -> %d", recorder.Code)
	}
	body := recorder.Body.String()

	doc, err := html.Parse(strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for n := range doc.Descendants() {
		if n.Type != html.ElementNode || n.Data != "form" {
			continue
		}
		attrs := map[string]string{}
		for _, a := range n.Attr {
			attrs[a.Key] = a.Val
		}
		if attrs["id"] != "locale-form" {
			continue
		}
		u, err := url.ParseRequestURI(attrs["action"])
		if err != nil || attrs["method"] != "post" || u.Path != "/admin/settings/locales/save" || u.IsAbs() || u.Query().Get("project") != projectID {
			t.Fatalf("错误的语言提交表单 %v", attrs)
		}
		found = true
	}
	if !found {
		t.Fatal("未渲染语言提交表单")
	}

	for _, want := range []string{
		`<span class="fold-title">语言</span>`,
		`id="locale-rows"`,
		`name="langs" value="zh-CN"`,
		`name="langs" value="en-US"`,
		`name="defaultIndex" value="0" checked`,
		`name="enabledIndex" value="1" checked`,
		`formaction="/admin/settings/locales/rows"`, `name="action" value="add"`, `data-write-include="locale-form"`, `form="locale-remove"`, `name="removeIndex"`,
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("设置页缺少 %q", want)
		}
	}
}

func TestLocaleRowsFragmentAddAndRemove(t *testing.T) {
	router, projects, projectID, _ := newSiteLocalesEnv(t)
	ctx := context.Background()
	if _, err := projects.SaveLocales(ctx, &projectdto.LocalesSaveReq{
		ProjectID: projectID,
		Locales:   []projectdto.LocaleItem{{Lang: "zh-CN", IsDefault: true}, {Lang: "en-US"}},
	}); err != nil {
		t.Fatalf("初始化语言清单失败: %v", err)
	}

	added := postForm(t, router, "/admin/settings/locales/rows", url.Values{
		"projectId": {projectID}, "action": {"add"}, "newLang": {"ja"},
		"langs": {"zh-CN", "en-US"}, "defaultIndex": {"0"}, "enabledIndex": {"0", "1"},
	})
	if added.Code != http.StatusOK {
		t.Fatalf("行片段(增) -> %d", added.Code)
	}
	if !strings.Contains(added.Body.String(), `name="langs" value="ja"`) {
		t.Fatalf("增行后片段缺少新语言\n%s", added.Body.String())
	}

	if rows := localeLangs(t, projects, projectID); len(rows) != 2 {
		t.Fatalf("行片段不应落库，实际 %d 行", len(rows))
	}

	removed := postForm(t, router, "/admin/settings/locales/rows", url.Values{
		"projectId": {projectID}, "action": {"remove"}, "removeIndex": {"0"},
		"langs": {"zh-CN", "en-US"}, "defaultIndex": {"0"}, "enabledIndex": {"0", "1"},
	})
	if removed.Code != http.StatusOK {
		t.Fatalf("行片段(删) -> %d", removed.Code)
	}
	body := removed.Body.String()
	if strings.Contains(body, `value="zh-CN"`) {
		t.Fatalf("删行后片段仍含被删语言\n%s", body)
	}
	if !strings.Contains(body, `name="langs" value="en-US"`) || !strings.Contains(body, `name="defaultIndex" value="0" checked`) {
		t.Fatalf("删默认语言后默认标记应顺延\n%s", body)
	}
}

func TestSaveSiteLocalesPersists(t *testing.T) {
	router, projects, projectID, _ := newSiteLocalesEnv(t)

	saved := postForm(t, router, "/admin/settings/locales/save", url.Values{
		"projectId":    {projectID},
		"langs":        {"zh-CN", "en-US", "ja"},
		"defaultIndex": {"0"},
		"enabledIndex": {"0", "1"},
	})
	if saved.Code != http.StatusOK {
		t.Fatalf("保存成功应 200 渲染成功片段，实际 %d：%s", saved.Code, saved.Body.String())
	}
	// 整页跳转提示已清退：成功交共享出口，单根状态节点由公共组件声明。
	body := saved.Body.String()
	if !strings.Contains(body, `role="status"`) || !strings.Contains(body, "</p>") {
		t.Fatalf("响应不是共享成功出口的单根状态节点：\n%s", body)
	}

	rows := localeLangs(t, projects, projectID)
	if len(rows) != 3 {
		t.Fatalf("应落库 3 种语言，实际 %d", len(rows))
	}
	if rows[0].Lang != "zh-CN" || !rows[0].IsDefault || !rows[0].Enabled {
		t.Fatalf("默认语言应为启用的 zh-CN：%+v", rows[0])
	}
	if rows[2].Lang != "ja" || rows[2].Enabled {
		t.Fatalf("ja 应为禁用状态：%+v", rows[2])
	}
}

func TestSaveSiteLocalesValidation(t *testing.T) {
	router, projects, projectID, _ := newSiteLocalesEnv(t)
	ctx := context.Background()
	if _, err := projects.SaveLocales(ctx, &projectdto.LocalesSaveReq{
		ProjectID: projectID,
		Locales:   []projectdto.LocaleItem{{Lang: "zh-CN", IsDefault: true}},
	}); err != nil {
		t.Fatalf("初始化语言清单失败: %v", err)
	}

	cases := []struct {
		name string
		form url.Values
	}{
		{"空清单", url.Values{"projectId": {projectID}}},
		{"默认语言未启用", url.Values{
			"projectId": {projectID}, "langs": {"zh-CN", "en-US"}, "defaultIndex": {"1"},
		}},
		{"语言码非法", url.Values{
			"projectId": {projectID}, "langs": {"zh CN"}, "defaultIndex": {"0"}, "enabledIndex": {"0"},
		}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			recorder := postForm(t, router, "/admin/settings/locales/save", c.form)
			if recorder.Code != http.StatusBadRequest {
				t.Fatalf("校验失败应返回 400 错误片段，实际 %d：%s", recorder.Code, recorder.Body.String())
			}
			body := recorder.Body.String()
			if !strings.Contains(body, `data-ui-error`) || !strings.Contains(body, "语言清单不合法") {
				t.Fatalf("缺少结构化校验失败片段\n%s", body)
			}

			rows := localeLangs(t, projects, projectID)
			if len(rows) != 1 || rows[0].Lang != "zh-CN" {
				t.Fatalf("校验失败不应落库，实际 %+v", rows)
			}
		})
	}
}
