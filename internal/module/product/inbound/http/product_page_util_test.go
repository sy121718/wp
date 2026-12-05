package producthttp

import (
	"go_wp/pkg/web"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

type hxStubRender struct{}

func (s *hxStubRender) View(w http.ResponseWriter, _ *http.Request, _ int, name string, _ any) error {
	return (&hxStubInstance{name: name}).View(w, nil, 0, name, nil)
}

type hxStubInstance struct{ name string }

func (i *hxStubInstance) View(w http.ResponseWriter, _ *http.Request, _ int, _ string, _ any) error {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_, err := w.Write([]byte("FRAG:" + i.name))
	return err
}

func newHXContext(t *testing.T, hxHeader, body string) (*web.Ctx, *httptest.ResponseRecorder) {
	t.Helper()
	rec := httptest.NewRecorder()
	c := web.NewContextWith(rec, httptest.NewRequest(http.MethodPost, "/admin/products/create", strings.NewReader(body)), web.ProtocolHTMLFragment, &hxStubRender{})
	if hxHeader != "" {
		c.Request().Header.Set("HX-Request", hxHeader)
	}
	if body != "" {
		c.Request().Header.Set("Content-Type", "application/x-www-form-urlencoded")
	}
	return c, rec
}
