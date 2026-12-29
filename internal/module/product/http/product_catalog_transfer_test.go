package producthttp

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"go_wp/pkg/casbin"
	json "go_wp/pkg/jsonx"
	"go_wp/pkg/view"
	"go_wp/pkg/web"
)

// 在生产路由上逐项撤回权限，检查守卫先于参数绑定执行且沿用数据 JSON 协议。
func TestCatalogTransferChecksEveryPermission(t *testing.T) {
	engine := web.New(nil)
	view.InstallOnRouter(engine)
	pages := engine.Group("/admin", func(c *web.Ctx) {
		c.Set("user_id", int64(51))
		c.Next()
	}).Page()
	registerProductPages(pages, &ProductHandle{})
	for _, tc := range []struct {
		method, path string
		guards       []string
	}{
		{http.MethodPost, "/admin/products/import-drafts", []string{"/api/product/create", "/api/product/attribute/create", "/api/product/variant/save"}},
		{http.MethodGet, "/admin/products/export-drafts", []string{"/api/product/export", "/admin/products", "/api/product/get", "/api/product/attribute/get"}},
	} {
		for _, missing := range append(tc.guards, "") {
			t.Run(tc.method+missing, func(t *testing.T) {
				enforcer, err := casbin.NewMemoryEnforcerForTest()
				if err != nil {
					t.Fatal(err)
				}
				t.Cleanup(casbin.InstallEnforcerForTest(enforcer))
				for _, guard := range tc.guards {
					if guard == missing {
						continue
					}
					if ok, err := enforcer.AddPolicy("51", guard, tc.method, "test"); err != nil || !ok {
						t.Fatalf("添加测试权限 %s 失败，%v", guard, err)
					}
				}
				rec := httptest.NewRecorder()
				req := httptest.NewRequest(tc.method, tc.path, strings.NewReader("{}"))
				req.Header.Set("Content-Type", "application/json")
				engine.ServeHTTP(rec, req)
				want := http.StatusForbidden
				if missing == "" {
					want = http.StatusBadRequest
				}
				var result struct {
					Code int `json:"code"`
				}
				if rec.Code != want || json.Unmarshal(rec.Body.Bytes(), &result) != nil || result.Code != want || !strings.HasPrefix(rec.Header().Get("Content-Type"), "application/json") {
					t.Fatalf("缺少 %q 时应返回 HTTP %d JSON，收到 %d %s", missing, want, rec.Code, rec.Body)
				}
			})
		}
	}
}
