package inventoryhttp

import (
	"go_wp/pkg/web"
	"go_wp/pkg/web/webtest"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

type hxStubRender struct{}

func (s *hxStubRender) View(_ http.ResponseWriter, _ *http.Request, _ int, name string, _ any) error {
	return nil
}

func (s *hxStubRender) Instance(name string, _ any) web.Renderer {
	return &hxStubInstance{name: name}
}

type hxStubInstance struct{ name string }

func (i *hxStubInstance) View(_ http.ResponseWriter, _ *http.Request, _ int, _ string, _ any) error {
	return nil
}

func (i *hxStubInstance) WriteContentType(w http.ResponseWriter) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
}

func (i *hxStubInstance) Render(w http.ResponseWriter) error {

	i.WriteContentType(w)
	_, err := w.Write([]byte("FRAG:" + i.name))
	return err
}

func newHXContext(t *testing.T, hxHeader, body string) (*web.Ctx, *httptest.ResponseRecorder) {
	t.Helper()
	rec := httptest.NewRecorder()
	c := webtest.Context(nil, rec)
	c.SetRequest(httptest.NewRequest(http.MethodPost, "/admin/inventory/warehouses/create", strings.NewReader(body)))
	if hxHeader != "" {
		c.Request().Header.Set("HX-Request", hxHeader)
	}
	if body != "" {
		c.Request().Header.Set("Content-Type", "application/x-www-form-urlencoded")
	}
	return c, rec
}
