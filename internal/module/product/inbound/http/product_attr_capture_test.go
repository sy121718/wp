package producthttp

import (
	"go_wp/pkg/web"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

type captureRender struct {
	name string
	data any
}

func (r *captureRender) View(w http.ResponseWriter, _ *http.Request, _ int, name string, data any) error {
	r.name, r.data = name, data
	return discardRender{}.View(w, nil, 0, name, data)
}

type discardRender struct{}

func (discardRender) View(w http.ResponseWriter, _ *http.Request, _ int, _ string, _ any) error {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	return nil
}

func (discardRender) Render(w http.ResponseWriter) error { return nil }

func capturedData(t *testing.T, cap *captureRender) map[string]any {
	t.Helper()
	data, ok := cap.data.(map[string]any)
	if !ok {
		t.Fatalf("片段 data 类型 = %T，want map[string]any", cap.data)
	}
	return data
}

func newAttrCaptureContext(t *testing.T, hxHeader, body string) (*web.Ctx, *httptest.ResponseRecorder, *captureRender) {
	t.Helper()
	rec := httptest.NewRecorder()
	cap := &captureRender{}
	c := web.NewContextWith(rec, httptest.NewRequest(http.MethodPost, "/admin/product-attributes/create", strings.NewReader(body)), web.ProtocolHTMLFragment, cap)
	if hxHeader != "" {
		c.Request().Header.Set("HX-Request", hxHeader)
	}
	if body != "" {
		c.Request().Header.Set("Content-Type", "application/x-www-form-urlencoded")
	}
	return c, rec, cap
}
