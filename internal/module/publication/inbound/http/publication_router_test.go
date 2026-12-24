package pubhttp_test

import (
	"context"
	pubhttp "go_wp/internal/module/publication/inbound/http"
	"go_wp/pkg/auth"
	pkgcasbin "go_wp/pkg/casbin"
	mw "go_wp/pkg/middleware"
	"go_wp/pkg/platform"
	"go_wp/public/schema"
	"go_wp/public/test/support"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"go_wp/internal/templates"
	"go_wp/pkg/view"
	"go_wp/pkg/view/jet"
	"go_wp/pkg/web"
)

func TestSEOAuditRequiresBothExistingPermissions(t *testing.T) {
	db := support.NewMigratedPGTestDB(t)
	if err := support.SeedTestAdmin(t, db, support.TestAdminUsername, support.TestAdminPassword); err != nil {
		t.Fatal(err)
	}
	if err := schema.Apply(db); err != nil {
		t.Fatal(err)
	}
	for _, item := range []struct{ code, path string }{
		{"publication:seo_audit", "/api/publication/seo-audit"},
		{"seo:audit", "/api/seo/audit"},
	} {
		var n int64
		if err := db.Raw("SELECT COUNT(*) FROM sys_resource WHERE permission_code = ? AND api_path = ? AND api_method = 'POST' AND status = 1", item.code, item.path).Scan(&n).Error; err != nil || n != 1 {
			t.Fatalf("权限点 %s 路径 %s 缺失: count=%d err=%v", item.code, item.path, n, err)
		}
	}
	if err := pkgcasbin.Close(); err != nil {
		t.Fatal(err)
	}
	if err := pkgcasbin.InitCasbin(db); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = pkgcasbin.Close() })

	if err := support.SetupRedisForTest(t); err != nil {
		t.Skipf("本地 Redis 不可用: %v", err)
	}
	const subject = "987654321"
	sessionID, err := auth.NewSessionID()
	if err != nil {
		t.Fatal(err)
	}
	if err := auth.SaveUserSession(context.Background(), &auth.UserSession{
		ID: 987654321, SessionID: sessionID, Username: "seo-audit-role", Status: 1,
	}, time.Minute); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = auth.DeleteUserSession(context.Background(), 987654321) })
	cookieEngine := web.New(nil)
	cookieEngine.GET("/session", func(c *web.Ctx) {
		if err := auth.SaveCookieSession(c, &auth.CookieSession{SessionID: sessionID}, false); err != nil {
			t.Error(err)
		}
	})
	cookieWriter := httptest.NewRecorder()
	cookieEngine.ServeHTTP(cookieWriter, httptest.NewRequest(http.MethodGet, "/session", nil))
	cookie := cookieWriter.Result().Cookies()
	if len(cookie) == 0 {
		t.Fatal("测试会话 Cookie 创建失败")
	}
	r := web.New(nil)
	// 真实端点返回 HTML 片段，缺少渲染器会把正常的拒绝响应变成 500。
	r.SetRenderer(templates.NewJetHTMLRender("../../../../templates", true))
	view.InstallOnRouter(r)
	r.Use(func(c *web.Ctx) { jet.AttachScope(c); c.Next() })
	api := r.Group("/api", func(c *web.Ctx) {
		c.Set("user_id", int64(987654321))
	}, mw.CasbinMiddleware())
	pubhttp.NewPublicationModule(pubhttp.PublicationDeps{Platform: &platform.Platform{DB: db, API: api}}).Setup()
	if err := r.Group("/api/publication").BindViews(); err != nil {
		t.Fatal(err)
	}
	request := func() int {
		t.Helper()
		req := httptest.NewRequest(http.MethodPost, "/api/publication/seo-audit", strings.NewReader("project="))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		req.AddCookie(cookie[0])
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
		return w.Code
	}
	if status := request(); status != http.StatusForbidden {
		t.Fatalf("无权限用户得到 %d", status)
	}
	enforcer := pkgcasbin.GetEnforcer()
	if _, err := enforcer.AddPolicy(subject, "/api/publication/seo-audit", "POST", "publication:seo_audit"); err != nil {
		t.Fatal(err)
	}
	if status := request(); status != http.StatusForbidden {
		t.Fatalf("仅 publication 权限用户得到 %d", status)
	}
	if _, err := enforcer.RemovePolicy(subject, "/api/publication/seo-audit", "POST", "publication:seo_audit"); err != nil {
		t.Fatal(err)
	}
	if _, err := enforcer.AddPolicy(subject, "/api/seo/audit", "POST", "seo:audit"); err != nil {
		t.Fatal(err)
	}
	if status := request(); status != http.StatusForbidden {
		t.Fatalf("仅 SEO 权限用户得到 %d", status)
	}
	if _, err := enforcer.AddPolicy(subject, "/api/publication/seo-audit", "POST", "publication:seo_audit"); err != nil {
		t.Fatal(err)
	}
	if status := request(); status != http.StatusBadRequest {
		t.Fatalf("同时拥有两个权限但缺参数的用户得到 %d，预期进入业务 handler", status)
	}
}
