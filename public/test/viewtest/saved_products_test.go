package viewtest

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	cartservice "go_wp/internal/module/cart/service"
	"go_wp/internal/templates"
	"go_wp/pkg/view"
	"go_wp/pkg/web/webtest"
)

func TestSavedEmptyGuest(t *testing.T) {
	rec := httptest.NewRecorder()
	c := webtest.Context(nil, rec)
	c.SetRenderer(templates.NewJetHTMLRender("", false))
	c.SetRequest(httptest.NewRequest(http.MethodGet, "/api/site/cart/ui/saved", nil))
	view.AttachScope(c)
	if err := c.Fragment("site/saved_products.html", &cartservice.SavedBoard{ProjectID: "project", Currency: "CNY", Anonymous: true, WishlistEnabled: true, CompareEnabled: true}).Render(c); err != nil {
		t.Fatal(err)
	}
	if rec.Code != http.StatusOK || len(c.Errors()) != 0 || !strings.Contains(rec.Body.String(), "data-saved-board") {
		t.Fatalf("空清单 %d %v %s", rec.Code, c.Errors(), rec.Body)
	}
}
