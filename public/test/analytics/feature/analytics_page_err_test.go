package feature

import (
	"context"
	"errors"
	pageview "go_wp/pkg/view"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	analyticscontract "go_wp/internal/module/analytics/contract"
	analyticsdto "go_wp/internal/module/analytics/dto"
	analyticsenums "go_wp/internal/module/analytics/enums"
	analyticshttp "go_wp/internal/module/analytics/inbound/http"
	projectcontract "go_wp/internal/module/project/contract"
	"go_wp/internal/templates"
	text "go_wp/pkg/view/jet"
	"go_wp/pkg/web"
)

const analyticsProjectListErrText = `pq: relation "projects" does not exist (SQLSTATE 42P01)`

type analyticsFailingProjects struct {
	projectcontract.ProjectService
}

func (analyticsFailingProjects) List(context.Context) ([]projectcontract.ProjectResp, error) {
	return nil, errors.New(analyticsProjectListErrText)
}

func serveAnalyticsPageOnce(t *testing.T, handler any, path string) *httptest.ResponseRecorder {
	t.Helper()
	newAnalyticsAuthzEnv(t)
	engine := web.New(nil)
	engine.SetRenderer(templates.NewJetHTMLRender(filepath.Join("..", "..", "..", "..", "internal", "templates"), true))
	pageview.InstallOnRouter(engine)
	engine.Use(func(c *web.Ctx) { text.AttachScope(c); c.Next() })
	engine.Scene("analytics").Page().GET("/admin/seo", handler)
	rec := httptest.NewRecorder()
	engine.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
	return rec
}

func assertAnalyticsErrorResponse(t *testing.T, rec *httptest.ResponseRecorder, want int, forbid []string) string {
	t.Helper()
	if rec.Code != want {
		t.Fatalf("状态码应 %d，实际 %d：%s", want, rec.Code, rec.Body.String())
	}
	if ct := rec.Header().Get("Content-Type"); !strings.Contains(ct, "text/html") {
		t.Fatalf("页面失败必须是 HTML，实际 Content-Type=%q", ct)
	}
	body := rec.Body.String()
	if strings.Contains(body, `"code"`) && strings.Contains(body, `"message"`) {
		t.Errorf("页面失败不应退回 JSON 信封：%s", body)
	}
	if strings.TrimSpace(body) == "" {
		t.Errorf("页面失败应渲染安全错误内容")
	}
	for _, bad := range forbid {
		if strings.Contains(body, bad) {
			t.Errorf("响应不应出现 %q：%s", bad, body)
		}
	}
	return body
}

type analyticsSummaryErrStub struct {
	analyticscontract.AnalyticsService
	err error
}

func (f analyticsSummaryErrStub) Summary(context.Context, *analyticsdto.SummaryReq) (*analyticscontract.SummaryResp, error) {
	return nil, f.err
}

// SEO 页两处取数失败按生产 HTML 页面协议返回 500 且不泄漏内部错误。
func TestSEOPageFailuresReturnHTML(t *testing.T) {
	t.Run("站点列表失败", func(t *testing.T) {
		p := analyticshttp.NewHandle(nil, analyticsFailingProjects{})
		rec := serveAnalyticsPageOnce(t, p.SEOPage, "/admin/seo")
		assertAnalyticsErrorResponse(t, rec, http.StatusInternalServerError, []string{
			analyticsProjectListErrText, "SQLSTATE", "42P01", analyticsenums.ErrAnalyticsInternal,
			"站点列表暂时读取失败",
		})
	})

	t.Run("热门路径失败", func(t *testing.T) {
		p := analyticshttp.NewHandle(analyticsSummaryErrStub{err: errors.New(analyticsProjectListErrText)}, authzProjects{})
		rec := serveAnalyticsPageOnce(t, p.SEOPage, "/admin/seo?project=p-1")
		assertAnalyticsErrorResponse(t, rec, http.StatusInternalServerError, []string{
			"SQLSTATE", analyticsenums.ErrAnalyticsInternal, "热门路径暂时读取失败",
		})
	})
}
