package masterdatahttp

import (
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	masterdataservice "go_wp/internal/module/masterdata/service"
	"go_wp/internal/templates"
	"go_wp/pkg/casbin"
	mw "go_wp/pkg/middleware"
	"go_wp/pkg/view"
	"go_wp/pkg/view/jet"
	"go_wp/pkg/web"
)

// 商品页权限不授予审计数据权限。用无效编号验证守卫先于业务校验，避免依赖数据库。
func TestTimelineRequiresEntityReadPermission(t *testing.T) {
	enforcer, err := casbin.NewMemoryEnforcerForTest()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(casbin.InstallEnforcerForTest(enforcer))
	r := web.New(nil)
	view.InstallOnRouter(r)
	r.SetRenderer(templates.NewJetHTMLRender(filepath.Join("..", "..", "..", "templates"), true))
	pages := r.Group("/admin", func(c *web.Ctx) { jet.AttachScope(c); c.Set("user_id", int64(51)); c.Next() })
	setupMasterDataPages(pages, masterdataservice.NewService(nil, nil), nil)
	if err := pages.BindViews(); err != nil {
		t.Fatal(err)
	}
	const path = "/admin/masterdata/changes/timeline"
	const resource = "/api/masterdata/change/entity"
	if guard, ok := r.RouteMeta("GET", path, mw.RouteAuthzMetaKey); !ok || guard != (mw.AuthzTarget{Obj: resource, Act: "GET"}) {
		t.Fatalf("片段的授权目标错误 %v", guard)
	}
	for _, tc := range []struct {
		grant  string
		status int
	}{
		{"/admin/products", http.StatusForbidden},
		{"/api/masterdata/change/list", http.StatusForbidden},
		{resource, http.StatusBadRequest},
	} {
		if ok, err := enforcer.AddPolicy("51", tc.grant, "GET", "test"); err != nil || !ok {
			t.Fatalf("授权 %s 失败 %v", tc.grant, err)
		}
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path+"?entityType=product&entityId=invalid", nil))
		if rec.Code != tc.status || !strings.HasPrefix(rec.Header().Get("Content-Type"), "text/html") {
			t.Fatalf("授权 %s 后，期望 HTML %d，实际 %d %s", tc.grant, tc.status, rec.Code, rec.Body.String())
		}
	}
}
