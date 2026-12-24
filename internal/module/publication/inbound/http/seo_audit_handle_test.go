package pubhttp

import (
	"context"
	"errors"
	pubdto "go_wp/internal/module/publication/dto"
	pubenums "go_wp/internal/module/publication/enums"
	pubservice "go_wp/internal/module/publication/service"
	"go_wp/internal/templates"
	"go_wp/pkg/facing"
	pageview "go_wp/pkg/view"
	text "go_wp/pkg/view/jet"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"strings"
	"testing"

	"go_wp/pkg/web"
)

const testProject = "11111111-1111-4111-8111-111111111111"
const testSite = "22222222-2222-4222-8222-222222222222"
const rawLeak = `<img src=x onerror=alert(1)> & "quote" 'tick' ` + "`backtick`" + ` private-path:/srv/artifacts/secret`

func seoAuditEngine(t *testing.T, run func(context.Context, *pubdto.SeoAuditReq) (pubservice.AuditResult, error)) *web.Router {
	t.Helper()
	r := web.New(nil)
	r.SetRenderer(templates.NewJetHTMLRender(filepath.Join("..", "..", "..", "..", "templates"), true))
	pageview.InstallOnRouter(r)
	r.Use(func(c *web.Ctx) { text.AttachScope(c); c.Next() })
	r.Group("").Fragment().POST("/api/publication/seo-audit", NewSeoAuditHandle(run).SeoAudit)
	if err := r.Group("/api/publication").BindViews(); err != nil {
		t.Fatal(err)
	}
	return r
}

func assertNoRedirect(t *testing.T, w *httptest.ResponseRecorder) {
	t.Helper()
	if w.Code >= 300 && w.Code < 400 {
		t.Fatalf("写动作不得重定向，实际 %d Location=%q", w.Code, w.Header().Get("Location"))
	}
	if loc := w.Header().Get("Location"); loc != "" {
		t.Fatalf("写动作不得给 Location，实际 %q", loc)
	}
	if hx := w.Header().Get("HX-Redirect"); hx != "" {
		t.Fatalf("写动作不得给 HX-Redirect，实际 %q", hx)
	}
}

func TestSEOAuditHTMLContract(t *testing.T) {
	issue := pubservice.AuditIssue{Path: "/a", Item: "title_missing", Level: "error"}
	ok := pubservice.AuditResult{Scanned: 2, Count: 1, Issues: []pubservice.AuditIssue{issue}}
	clean := pubservice.AuditResult{Scanned: 2, Count: 0, Issues: []pubservice.AuditIssue{}}

	cases := []struct {
		name        string
		form        url.Values
		runErr      error
		result      pubservice.AuditResult
		wantStatus  int
		wantIssues  bool
		wantClean   bool
		wantNoCall  bool
		wantProject string
	}{
		{
			name: "合法表单按工程运行", form: url.Values{"project": {testProject}, "siteId": {testSite}},
			result: ok, wantStatus: http.StatusOK, wantIssues: true, wantProject: testProject,
		},
		{
			name: "没有问题走 clean 档", form: url.Values{"project": {testProject}, "siteId": {testSite}},
			result: clean, wantStatus: http.StatusOK, wantClean: true, wantProject: testProject,
		},
		{
			name: "缺工程由绑定器拒绝", form: url.Values{},
			wantNoCall: true, wantStatus: http.StatusBadRequest,
		},
		{
			name: "业务错误按声明的状态码", form: url.Values{"project": {testProject}, "siteId": {testSite}},
			runErr: pubenums.ErrProjectMissing(), wantStatus: http.StatusBadRequest, wantProject: testProject,
		},
		{
			name: "基础设施错误 500 且不泄漏原文", form: url.Values{"project": {testProject}, "siteId": {testSite}},
			runErr: errors.New("open /srv/artifacts: permission denied"), wantStatus: http.StatusInternalServerError, wantProject: testProject,
		},
		{
			name: "声明了 409 的错误按 409", form: url.Values{"project": {testProject}, "siteId": {testSite}},
			runErr:     facing.WithStatus(pubenums.Err(pubenums.ErrReceiptPending), http.StatusConflict),
			wantStatus: http.StatusConflict, wantProject: testProject,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var gotProject string
			callCount := 0
			run := func(_ context.Context, req *pubdto.SeoAuditReq) (pubservice.AuditResult, error) {
				callCount++
				gotProject = req.Project
				if req.SiteID != testSite {
					t.Fatal("站点未原样传递")
				}
				if tc.runErr != nil {
					return pubservice.AuditResult{}, tc.runErr
				}
				return tc.result, nil
			}
			r := seoAuditEngine(t, run)
			req := httptest.NewRequest(http.MethodPost, "/api/publication/seo-audit", strings.NewReader(tc.form.Encode()))
			req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
			w := httptest.NewRecorder()
			r.ServeHTTP(w, req)

			if w.Code != tc.wantStatus {
				t.Fatalf("状态码 = %d，want %d，body=%s", w.Code, tc.wantStatus, w.Body.String())
			}
			assertNoRedirect(t, w)
			if !strings.HasPrefix(w.Header().Get("Content-Type"), "text/html") {
				t.Fatalf("界面响应必须是 HTML，实际 %q", w.Header().Get("Content-Type"))
			}
			if tc.wantNoCall && callCount != 0 || !tc.wantNoCall && callCount != 1 || gotProject != tc.wantProject {
				t.Fatalf("service 调用次数 = %d，工程 = %q，want %q", callCount, gotProject, tc.wantProject)
			}
			body := w.Body.String()
			if strings.Contains(strings.ToLower(body), "<html") || w.Header().Get("X-UI-Action") != "" {
				t.Fatalf("体检只允许返回局部 HTML：%s", body)
			}
			if tc.wantStatus != http.StatusOK {
				if !strings.Contains(body, "data-ui-error") {
					t.Fatalf("失败应渲染错误区：%s", body)
				}
				for _, leak := range []string{rawLeak, "private-path", "/srv/artifacts", "permission denied"} {
					if strings.Contains(body, leak) {
						t.Fatalf("响应泄漏内部原文 %q：%s", leak, body)
					}
				}
				return
			}
			if tc.wantIssues {
				if !strings.Contains(body, `data-seo-audit-state="issues"`) || !strings.Contains(body, "/a") {
					t.Fatalf("问题档应渲染路径：%s", body)
				}
				if strings.Contains(body, "{scanned}") || strings.Contains(body, "{count}") {
					t.Fatalf("参数句未替换：%s", body)
				}
				return
			}
			if tc.wantClean && !strings.Contains(body, `data-seo-audit-state="clean"`) {
				t.Fatalf("无问题应渲染 clean 档：%s", body)
			}
		})
	}
}

func TestSEOAuditEmptyArtifactsRendersEmptyState(t *testing.T) {
	run := func(context.Context, *pubdto.SeoAuditReq) (pubservice.AuditResult, error) {
		return pubservice.AuditResult{Scanned: 0, Count: 0, Issues: []pubservice.AuditIssue{}}, nil
	}
	r := seoAuditEngine(t, run)
	req := httptest.NewRequest(http.MethodPost, "/api/publication/seo-audit", strings.NewReader("project="+testProject+"&siteId="+testSite))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), `data-seo-audit-state="empty"`) {
		t.Fatalf("没有产物应渲染 empty 档：%d %s", w.Code, w.Body.String())
	}
}
