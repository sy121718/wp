package producthttp

import (
	"go_wp/pkg/web/webtest"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	ginrender "github.com/gin-gonic/gin/render"
	"go_wp/pkg/web"
)

type captureRender struct {
	name string
	data any
}

func (r *captureRender) Instance(name string, data any) ginrender.Render {
	r.name, r.data = name, data
	return discardRender{}
}

type discardRender struct{}

func (discardRender) WriteContentType(w http.ResponseWriter) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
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
	c := webtest.Context(nil, rec)
	cap := &captureRender{}
	engine.SetRenderer(cap)
	c.SetRequest(httptest.NewRequest(http.MethodPost, "/admin/product-attributes/create", strings.NewReader(body)))
	if hxHeader != "" {
		c.Request().Header.Set("HX-Request", hxHeader)
	}
	if body != "" {
		c.Request().Header.Set("Content-Type", "application/x-www-form-urlencoded")
	}
	return c, rec, cap
}
