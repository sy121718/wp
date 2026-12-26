package routers_test

import (
	"net/http"
	"testing"

	"go_wp/internal/routers"
	"go_wp/internal/templates"
	"go_wp/pkg/auth"
	"go_wp/pkg/cache"
	"go_wp/pkg/casbin"
	"go_wp/pkg/platform"
	"go_wp/pkg/view"
	"go_wp/pkg/web"
	"go_wp/public/test/support"
)

func TestAdminLogoutRequiresSessionAndCSRF(t *testing.T) {
	db := support.NewMigratedPGTestDB(t)
	if err := auth.Init(auth.Config{SessionSecret: "integration-admin-logout-secret"}); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = auth.Close() })
	if err := cache.Init(cache.Config{}); err != nil {
		support.FailIfRequiredRedis(t, err)
		t.Skipf("Redis 不可用 %v", err)
	}
	t.Cleanup(func() { _ = cache.Close() })
	if err := support.SeedTestAdmin(t, db, support.TestAdminUsername, support.TestAdminPassword); err != nil {
		t.Fatal(err)
	}
	e, err := casbin.NewMemoryEnforcerForTest()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(casbin.InstallEnforcerForTest(e))
	r := web.New(templates.NewJetHTMLRender("../templates", true))
	view.InstallOnRouter(r)
	routers.WireAdminSessionForTest(&platform.Platform{DB: db, Router: r, BaseAPI: r.Group("/api")})
	for _, path := range []string{"/api/admin/logout", "/admin/logout"} {
		t.Run(path, func(t *testing.T) {
			session, err := support.LoginAdminSession(t, r, support.TestAdminUsername, support.TestAdminPassword)
			if err != nil {
				t.Fatal(err)
			}
			check := func(cookie, csrf string, want int) {
				t.Helper()
				resp, err := support.SendRequest(r, support.RequestOptions{Method: http.MethodPost, Path: path, Headers: map[string]string{"Cookie": cookie, "X-CSRF-Token": csrf}})
				if err != nil {
					t.Fatal(err)
				}
				if resp.Code != want {
					t.Fatalf("登出 HTTP %d，预期 %d", resp.Code, want)
				}
			}
			check("", session.CSRFToken, http.StatusUnauthorized)
			check(session.Cookie, "", http.StatusForbidden)
			check(session.Cookie, session.CSRFToken, http.StatusOK)
			check(session.Cookie, session.CSRFToken, http.StatusUnauthorized)
		})
	}
}
