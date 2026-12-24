package contenthttp

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"strings"
	"testing"

	contentcontract "go_wp/internal/module/content/contract"
	contentdto "go_wp/internal/module/content/dto"
	"go_wp/internal/templates"
	pageview "go_wp/pkg/view"
	text "go_wp/pkg/view/jet"
	"go_wp/pkg/web"
)

type settingsReader struct {
	contentcontract.ContentService
	selected string
	err      error
}

func (s *settingsReader) GetContentSettings(_ context.Context, projectID string) (*contentdto.ContentSettingsResp, error) {
	s.selected = projectID
	return &contentdto.ContentSettingsResp{ArticlePageSize: 20}, s.err
}

// 文章设置页复用公共「前端模板绑定」部件：两个 slot 的标题、写端点与空态都必须渲染出来。
func TestArticleSettingsPageRendersBindingCard(t *testing.T) {
	svc := &settingsReader{}
	h := &Handle{svc: svc}
	e := articleSettingsBindEngine()
	old, strict := text.RoutePort()
	text.SetRoutePort(e.URL, false)
	t.Cleanup(func() { text.SetRoutePort(old, strict) })
	pageview.SetAdminPort(pageview.AdminPort{CanAccess: func(_ *web.Ctx, path, method string) bool {
		return path == "/api/content/update" && method == http.MethodPost
	}})
	t.Cleanup(func() { pageview.SetAdminPort(pageview.AdminPort{}) })
	e.Group("").Scene(articleSettingsErrScene).GET("/admin/articles/settings", h.ArticleSettingsPage).Page(ArticleSettingsPageTemplate)
	if err := e.Group("/admin/articles/settings").BindViews(); err != nil {
		t.Fatal(err)
	}
	rec := httptest.NewRecorder()
	e.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/admin/articles/settings?projectId=p1", nil))
	if rec.Code != http.StatusOK || svc.selected != "p1" {
		t.Fatalf("工程上下文丢失：%q，状态 %d", svc.selected, rec.Code)
	}
	body := rec.Body.String()
	for _, want := range []string{
		"前端模板绑定",
		"默认文章详情模板",
		"默认文章列表模板",
		`action="/admin/articles/settings/bind"`,
		`name="role" value="detail"`,
		`name="role" value="archive"`,
		"暂无模板",
		"条件分发与全部模板",
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("设置页缺少 %q", want)
		}
	}
}

func TestArticleSettingsPageRejectsReadFailure(t *testing.T) {
	svc := &settingsReader{err: errors.New("settings-internal-detail")}
	e := articleSettingsBindEngine()
	e.Group("").Scene(articleSettingsErrScene).GET("/admin/articles/settings", (&Handle{svc: svc}).ArticleSettingsPage).Page(ArticleSettingsPageTemplate)
	if err := e.Group("/admin/articles/settings").BindViews(); err != nil {
		t.Fatal(err)
	}
	rec := httptest.NewRecorder()
	e.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/admin/articles/settings?projectId=p1", nil))
	if rec.Code != http.StatusInternalServerError || !strings.Contains(rec.Header().Get("Content-Type"), "text/html") || strings.Contains(rec.Body.String(), svc.err.Error()) || strings.Contains(rec.Body.String(), "articlePageSize") {
		t.Fatalf("读取失败时不应渲染默认值或泄漏错误：%d %.300s", rec.Code, rec.Body.String())
	}
}

func articleSettingsBindEngine() *web.Router {
	e := web.New(nil)
	e.SetRenderer(templates.NewJetHTMLRender(filepath.Join("..", "..", "..", "..", "templates"), true))
	pageview.InstallOnRouter(e)
	e.Use(func(c *web.Ctx) { text.AttachScope(c); c.Next() })
	e.POST("/admin/articles/settings/bind", (&Handle{}).ArticleSettingsTemplateBind).Name("admin.content.settingsSave")
	return e
}

// 角色只接受 detail / archive：其它值属于参数错，按 HTML 失败出口返回 400。
func TestArticleSettingsTemplateBindRejectsUnknownRole(t *testing.T) {
	e := articleSettingsBindEngine()
	form := url.Values{"role": {"other"}, "templateId": {"t1"}}
	req := httptest.NewRequest(http.MethodPost, "/admin/articles/settings/bind", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	rec := httptest.NewRecorder()
	e.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("非法角色应 400，实际 %d", rec.Code)
	}
}
