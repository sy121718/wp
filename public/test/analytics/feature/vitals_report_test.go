package feature

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	projectservice "go_wp/internal/module/project/service"
	seohttp "go_wp/internal/module/seo/http"
	seoservice "go_wp/internal/module/seo/service"
	"go_wp/internal/templates"
	"go_wp/pkg/view"
	"go_wp/pkg/view/jet"
	"go_wp/pkg/web"
)

func vitalsReportRouter(t *testing.T, f *analyticsFixture) *web.Router {
	traffic := seoservice.NewService(f.db, "", projectservice.NewService(f.db))
	traffic.Link(seoservice.SeoLinkDeps{Sites: projectservice.NewSiteService(f.db, nil), Analytics: f.svc})
	r := web.New(nil)
	r.SetRenderer(templates.NewJetHTMLRender("../../../../internal/templates", true))
	view.InstallOnRouter(r)
	r.Use(view.FailureMiddleware(view.RenderFailure))
	r.Use(func(c *web.Ctx) { jet.AttachScope(c); c.Next() })
	r.GET("/admin/system/google", func(c *web.Ctx) {}).Name("admin.seo.systemGoogle")
	r.GET("/admin/traffic", seohttp.NewTrafficHandle(traffic).Page).Page("admin/traffic/overview.html")
	if err := r.Group("/admin/traffic").BindViews(); err != nil {
		t.Fatal(err)
	}
	return r
}

func TestVitalsReportReadsCollectedSamples(t *testing.T) {
	f := newAnalyticsFixture(t)
	r := vitalsReportRouter(t, f)
	report := func(extra, locale string, status int) string {
		t.Helper()
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, "/admin/traffic?view=vitals&project="+f.projectID+"&siteId="+f.siteID+extra, nil)
		req.Header.Set("Accept-Language", locale)
		r.ServeHTTP(rec, req)
		if rec.Code != status {
			t.Fatalf("报告状态码 %d，期望 %d，响应 %.360s", rec.Code, status, rec.Body.String())
		}
		return rec.Body.String()
	}
	if !strings.Contains(report("", "zh-CN", 200), "暂无访客性能样本") {
		t.Fatal("无样本不能展示合格成绩")
	}
	for i, path := range []string{"/news/story?private=1", "/products/desk"} {
		form := url.Values{"kind": {"vitals"}, "viewId": {strings.Repeat(string(rune('a'+i)), 32)}, "seq": {"1"}, "path": {path}, "lcp": {"2187"}, "cls": {"0.12"}}
		if i == 1 {
			form.Set("inp", "530")
		}
		if rec := f.postCollect(t, form, testUA); rec.Code != 204 {
			t.Fatalf("采集返回 %d", rec.Code)
		}
	}
	body := report("&device=desktop&path=news", "zh-CN", 200)
	for _, want := range []string{"2187 ms", "0.12", "530 ms", "2 个样本", "需改进", "较差", "/news/story", "暂无样本"} {
		if !strings.Contains(body, want) {
			t.Errorf("筛选后的页面或设备总览缺少 %q", want)
		}
	}
	for _, bad := range []string{"%!", "private=1", "/products/desk", "暂无访客性能样本"} {
		if strings.Contains(body, bad) {
			t.Errorf("报告含有意外内容 %q", bad)
		}
	}
	en := report("&device=mobile", "en-US", 200)
	if !strings.Contains(en, "No pages match these filters") || !strings.Contains(en, "Needs improvement") || strings.Contains(en, "/news/story") {
		t.Fatal("设备筛选错误或英文词条未生效")
	}
	report("&device=bot", "zh-CN", 400)
	if got := len(f.rows(t)); got != 0 {
		t.Fatalf("性能上报污染了浏览量，共 %d 条", got)
	}
}
