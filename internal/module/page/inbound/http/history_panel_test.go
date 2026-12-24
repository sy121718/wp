package pagehttp

import (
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

func TestHistoryPanelEmptyState(t *testing.T) {
	handle := NewPagesAdminHandle(nil, nil, nil, nil)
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
	if recorder.Code != http.StatusOK {
		t.Fatalf("状态码 %d", recorder.Code)
	}
	if !strings.Contains(recorder.Body.String(), "还没有修订历史") {
		t.Errorf("应输出空态提示，实际: %s", recorder.Body.String())
	}
}
