package contenthttp

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"strings"
	"testing"

	"go_wp/internal/templates"
	pageview "go_wp/pkg/view"
	text "go_wp/pkg/view/jet"
	"go_wp/pkg/web"
)

// 文章设置页复用公共「前端模板绑定」部件：两个 slot 的标题、写端点与空态都必须渲染出来。
func TestArticleSettingsPageRendersBindingCard(t *testing.T) {
	h := &articlePageHandle{}
	data, err := h.articleSettingsPageData(context.Background(), "p1")
	if err != nil {
		t.Fatalf("组装设置页数据失败：%v", err)
	}
	if data.SelectedProject != "p1" {
		t.Fatalf("工程上下文丢失：%q", data.SelectedProject)
	}
	body := renderAdminTemplate(t, ArticleSettingsPageTemplate, articleLayoutData(data))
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

func articleSettingsBindEngine() *web.Router {
	e := web.New(nil)
	e.SetRenderer(templates.NewJetHTMLRender(filepath.Join("..", "..", "..", "..", "templates"), true))
	e.Use(pageview.FailureMiddleware(pageview.RenderFailure))
	e.Use(pageview.UseSuccess(pageview.NewSuccessWriter()))
	e.Use(func(c *web.Ctx) { text.AttachScope(c); c.Next() })
	e.POST("/admin/articles/settings/bind", pageview.HTMLFragment,
		(&articlePageHandle{}).ArticleSettingsTemplateBind)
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
