package seohttp

import (
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	projectcontract "go_wp/internal/module/project/contract"
	seodto "go_wp/internal/module/seo/dto"
	"go_wp/internal/templates"
	"go_wp/pkg/binding"
	text "go_wp/pkg/view/jet"
	"go_wp/pkg/web"
)

func renderIndexingTemplate(t *testing.T, data *seodto.IndexingPageResp) string {
	t.Helper()
	engine := web.New(nil)
	engine.SetRenderer(templates.NewJetHTMLRender(filepath.Join("..", "..", "..", "..", "templates"), true))
	engine.Use(func(c *web.Ctx) {
		text.AttachScope(c)
		c.Next()
		for _, err := range c.Errors() {
			t.Fatalf("渲染产生错误: %v", err)
		}
	})
	engine.Group("").Page().GET("/admin/traffic/indexing", func(c *web.Ctx) {
		viewData := map[string]any{
			"Projects":       data.Projects,
			"Selected":       data.Selected,
			"Sites":          data.Sites,
			"SelectedSiteID": data.SelectedSiteID,
			"Run":            data.Run,
			"Summary":        data.Summary,
			"Reasons":        data.Reasons,
			"canAccess":      func(string, ...string) bool { return true },
		}
		c.HTML(http.StatusOK, "admin/traffic/indexing.html", viewData)
	})
	rec := httptest.NewRecorder()
	engine.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/admin/traffic/indexing", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("状态码 = %d，期望 200：%s", rec.Code, rec.Body.String())
	}
	return rec.Body.String()
}

func TestIndexingPageSiteFilterRender(t *testing.T) {
	siteA := "11111111-1111-1111-1111-111111111111"
	siteB := "22222222-2222-2222-2222-222222222222"
	sites := []projectcontract.SiteResp{
		{ID: siteA, ProjectID: "p-1", Code: "us", Name: "美国站"},
		{ID: siteB, ProjectID: "p-1", Code: "eu", Name: "欧洲站"},
	}

	assertNoNestedFormOrInlineStyle := func(t *testing.T, body string) {
		t.Helper()
		if strings.Contains(body, `style="`) {
			t.Errorf("页面不应包含内联 style 属性")
		}
		depth := 0
		re := regexp.MustCompile(`(?i)<(/?)form\b`)
		for _, m := range re.FindAllStringSubmatch(body, -1) {
			if m[1] == "/" {
				depth--
			} else {
				depth++
				if depth > 1 {
					t.Fatalf("检测到嵌套 <form> 标签")
				}
			}
		}
	}

	t.Run("单工程多站点：渲染 hidden project、站点下拉并透传 siteId 到 sitemap widget", func(t *testing.T) {
		body := renderIndexingTemplate(t, &seodto.IndexingPageResp{
			Projects:       []seodto.ProjectOption{{ID: "p-1", Name: "主工程"}},
			Selected:       "p-1",
			Sites:          sites,
			SelectedSiteID: siteA,
		})
		assertNoNestedFormOrInlineStyle(t, body)
		for _, want := range []string{
			`<input type="hidden" name="project" value="p-1">`,
			`id="index-site"`,
			`name="siteId"`,
			`全部站点`,
			`value="` + siteA + `" selected`,
			`美国站 (us)`,
			`欧洲站 (eu)`,
			`siteId=` + siteA,
		} {
			if !strings.Contains(body, want) {
				t.Errorf("页面缺少 %q", want)
			}
		}
	})

	t.Run("多工程多站点：工程与站点共用同一筛选表单", func(t *testing.T) {
		body := renderIndexingTemplate(t, &seodto.IndexingPageResp{
			Projects: []seodto.ProjectOption{
				{ID: "p-1", Name: "主工程"},
				{ID: "p-2", Name: "副工程"},
			},
			Selected:       "p-1",
			Sites:          sites,
			SelectedSiteID: "",
		})
		assertNoNestedFormOrInlineStyle(t, body)
		for _, want := range []string{
			`name="project"`,
			`name="siteId"`,
			`value="" selected`,
			`全部站点`,
		} {
			if !strings.Contains(body, want) {
				t.Errorf("页面缺少 %q", want)
			}
		}
		if strings.Contains(body, `siteId=`) {
			t.Errorf("未选站点时 sitemap widget URL 不应携带空 siteId 参数")
		}
	})

	t.Run("DTO siteId 绑定校验 UUID", func(t *testing.T) {
		engine := web.New(nil)
		engine.GET("/q", func(c *web.Ctx) {
			q, err := binding.ParseQuery[seodto.IndexingQuery](c)
			if err != nil {
				c.String(http.StatusBadRequest, "bad")
				return
			}
			c.String(http.StatusOK, q.SiteID)
		})
		const projID = "00000000-0000-4000-8000-000000000001"
		recOK := httptest.NewRecorder()
		engine.ServeHTTP(recOK, httptest.NewRequest(http.MethodGet, "/q?project="+projID+"&siteId="+siteA, nil))
		if recOK.Code != http.StatusOK || recOK.Body.String() != siteA {
			t.Fatalf("合法 UUID 应通过: code=%d body=%q", recOK.Code, recOK.Body.String())
		}
		recBad := httptest.NewRecorder()
		engine.ServeHTTP(recBad, httptest.NewRequest(http.MethodGet, "/q?project="+projID+"&siteId=not-a-uuid", nil))
		if recBad.Code != http.StatusBadRequest {
			t.Fatalf("非法 UUID 应返回 400: code=%d body=%q", recBad.Code, recBad.Body.String())
		}
		recBadProj := httptest.NewRecorder()
		engine.ServeHTTP(recBadProj, httptest.NewRequest(http.MethodGet, "/q?project=not-a-uuid&siteId="+siteA, nil))
		if recBadProj.Code != http.StatusBadRequest {
			t.Fatalf("非法 project UUID 应返回 400: code=%d body=%q", recBadProj.Code, recBadProj.Body.String())
		}
	})
}
