package feature

import (
	"context"
	"go_wp/internal/middleware/builtin"
	sysconfigservice "go_wp/internal/module/sysconfig/service"
	"go_wp/internal/templates"
	pkgcasbin "go_wp/pkg/casbin"
	"go_wp/pkg/i18n"
	mw "go_wp/pkg/middleware"
	"go_wp/pkg/view"
	"go_wp/pkg/web"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"testing"
	"time"
)

// TestAdminI18nRealBrowser 使用真实页面、会话、CSRF、权限、词库和原生表单验证词条交互。
func TestAdminI18nRealBrowser(t *testing.T) {
	if os.Getenv("GOWP_HTML_UI_BROWSER") != "1" {
		t.Skip("设置 GOWP_HTML_UI_BROWSER=1 验证真实词条页面")
	}
	fix := newI18nWriteFixture(t, nil)
	fix.allow(t)
	if _, err := pkgcasbin.GetEnforcer().AddPolicy(fix.userID, "/api/i18n/list", http.MethodGet, "i18n:view"); err != nil {
		t.Fatal(err)
	}
	view.SetAdminPort(view.AdminPort{
		CSRFToken: func(c *web.Ctx) string {
			tok, err := builtin.EnsureCSRFToken(c)
			if err != nil {
				t.Errorf("生成 CSRF 令牌失败: %v", err)
			}
			return tok
		},
		CanAccess: func(c *web.Ctx, path, method string) bool {
			// 词条页面的读取与编辑分别映射到列表、保存策略，使用实际挂载的授权目标。
			if route, found := fix.engine.LookupRoute(method, path); found {
				if target, ok := route.Meta(mw.RouteAuthzMetaKey).(mw.AuthzTarget); ok && target.Obj != "" {
					path, method = target.Obj, target.Act
				}
			}
			ok, err := mw.EnforceForUser(mw.GetUserID(c), path, method)
			return err == nil && ok
		},
	})
	t.Cleanup(func() { view.SetAdminPort(view.AdminPort{}) })
	pages := fix.engine.Group("/admin", mw.SessionAuthMiddleware())
	dict := sysconfigservice.NewService(fix.db, nil)
	setupI18nTestRoutes(pages, dict, nil)
	assets, err := templates.EmbeddedStaticFS()
	if err != nil {
		t.Fatal(err)
	}
	fix.engine.StaticFS("/static", assets)
	for _, width := range []string{"1440", "768", "375"} {
		key := "uiEntry" + width
		for _, lang := range []string{"en-US", "ja-JP"} {
			if err := i18n.SaveEntry(context.Background(), i18n.Entry{Key: key, Lang: lang, Value: "保留其它语言 " + lang, Category: "browser", Remark: "原备注"}); err != nil {
				t.Fatal(err)
			}
		}
	}
	// 保持请求在途以验证 drop 与禁用恢复；不替换业务处理或响应。
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost && r.URL.Path == "/api/i18n/save" {
			select {
			case <-time.After(100 * time.Millisecond):
			case <-r.Context().Done():
				return
			}
		}
		fix.engine.ServeHTTP(w, r)
	}))
	defer server.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 150*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "node", "--test", "../../../../internal/templates/testdata/html-ui/admin-i18n.cjs")
	cmd.Env = append(os.Environ(), "GOWP_HTML_UI_BASE_URL="+server.URL, "GOWP_HTML_UI_COOKIE="+fix.sess.Cookie)
	output, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("真实词条浏览器验收失败：%v\n%s", err, output)
	}
	t.Logf("%s", output)
	for _, width := range []string{"1440", "768", "375"} {
		for _, lang := range []string{"zh-CN", "en-US", "ja-JP"} {
			if _, exists := fix.entry(t, "uiEntry"+width, lang); exists {
				t.Fatalf("浏览器删除后词条仍在：%s/%s", width, lang)
			}
		}
	}
}
