package pagehttp

import (
	"context"
	"errors"
	pagecontract "go_wp/internal/module/page/contract"
	pagedto "go_wp/internal/module/page/dto"
	"go_wp/pkg/response"
	text "go_wp/pkg/view/jet"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"go_wp/internal/templates"
	pageview "go_wp/pkg/view"
	"go_wp/pkg/web"
)

type historySource struct {
	pagecontract.PageService
	err error
}

func (s historySource) ListRevisions(context.Context, *pagedto.RevisionReq) ([]pagedto.RevisionResp, error) {
	return nil, s.err
}
func historyResponse(t *testing.T, err error) *httptest.ResponseRecorder {
	t.Helper()
	handle := NewPagesAdminHandle(historySource{err: err}, nil, nil, nil)
	router := web.New(nil)
	pageview.InstallOnRouter(router)
	router.SetRenderer(templates.NewJetHTMLRender("../../../../templates", true))
	router.Use(func(c *web.Ctx) { text.AttachScope(c); c.Next() })
	router.Group("").Fragment().POST("/workbench/history", handle.HistoryPanel)
	if err := router.Group("/workbench").BindViews(); err != nil {
		t.Fatal(err)
	}

	form := url.Values{"pageId": {"page-1"}}
	recorder := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/workbench/history", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	router.ServeHTTP(recorder, req)
	return recorder
}
func TestHistoryPanelFailure(t *testing.T) {
	rec := historyResponse(t, errors.New("private SQLSTATE failure"))
	body := rec.Body.String()
	if rec.Code != http.StatusInternalServerError || !strings.Contains(body, response.InternalFallback) || strings.Contains(body, "SQLSTATE") || strings.Contains(body, "还没有修订历史") || strings.Contains(body, "</html>") {
		t.Fatalf("历史读取失败应返回脱敏错误片段，得到 %d %s", rec.Code, body)
	}
}
func TestHistoryPanelEmptyState(t *testing.T) {
	recorder := historyResponse(t, nil)
	if recorder.Code != http.StatusOK {
		t.Fatalf("状态码 %d", recorder.Code)
	}
	if !strings.Contains(recorder.Body.String(), "还没有修订历史") {
		t.Errorf("应输出空态提示，实际: %s", recorder.Body.String())
	}
}
