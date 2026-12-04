package feature

import (
	"net/http"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"golang.org/x/crypto/bcrypt"
	"gorm.io/gorm"

	"go_wp/internal/middleware/adminctx"
	builtin "go_wp/internal/middleware/builtin"
	adminhttp "go_wp/internal/module/admin/inbound/http"
	adminservice "go_wp/internal/module/admin/service"
	sysconfighttp "go_wp/internal/module/sysconfig/inbound/http"
	"go_wp/internal/module/sysconfig/outbound/runstat"
	sysconfigservice "go_wp/internal/module/sysconfig/service"
	"go_wp/internal/templates"
	"go_wp/pkg/captcha"
	pkgcasbin "go_wp/pkg/casbin"
	mw "go_wp/pkg/middleware"
	"go_wp/pkg/platform"
	pageview "go_wp/pkg/view"
	text "go_wp/pkg/view/jet"
	"go_wp/public/schema"
	"go_wp/public/test/support"
)

const diagPlainAdmin = "diag-plain-admin"

// TestDiagnosticsPageAuthz 覆盖诊断页的三档鉴权与降级渲染：
// 未登录 401、无策略的普通管理员 403、超管 200，且未接线组件显示 not_enabled。
func TestDiagnosticsPageAuthz(t *testing.T) {
	db := support.NewMigratedPGTestDB(t)
	if db == nil {
		t.Fatal("NewMigratedPGTestDB 返回 nil：没有拿到真实 PostgreSQL 库")
	}
	if err := support.SeedTestAdmin(t, db, support.TestAdminUsername, support.TestAdminPassword); err != nil {
		t.Fatalf("准备测试超管失败: %v", err)
	}
	if err := schema.Apply(db); err != nil {
		t.Fatalf("载入 schema 失败: %v", err)
	}
	if err := pkgcasbin.InitCasbin(db); err != nil {
		t.Fatalf("初始化 Casbin 失败: %v", err)
	}
	t.Cleanup(func() {
		if err := pkgcasbin.Close(); err != nil {
			t.Errorf("关闭 Casbin 失败: %v", err)
		}
		_ = captcha.Close()
	})

	seedDiagPlainAdmin(t, db)

	engine, cleanup, err := support.SetupTestBootstrap(support.BootstrapOptions{
		GinMode:         gin.TestMode,
		UseDefaultRoute: false,
		InitComponents:  false,
		RouteRegistrar: func(engine *gin.Engine) {
			engine.HTMLRender = templates.NewJetHTMLRender("../../../../internal/templates", true)
			engine.Use(pageview.FailureMiddleware(pageview.RenderFailure))
			engine.Use(pageview.UseSuccess(pageview.NewSuccessWriter()))
			engine.Use(func(c *gin.Context) { text.AttachScope(c); c.Next() })

			api := engine.Group("/api")
			mw.NewRouteGroupIn(mw.NewRegistry(), api).GET("/captcha", captcha.HTTPServe)
			adminAuthz := adminservice.NewService(db)
			adminPages := engine.Group("/admin",
				builtin.SessionAuthMiddleware(), builtin.CSRFMiddleware(),
				adminctx.PermContextMiddleware(adminAuthz))

			p := &platform.Platform{
				Router:     engine,
				BaseAPI:    api,
				API:        mw.NewRouteGroup(api.Group("", builtin.SessionAuthMiddleware(), builtin.CSRFMiddleware(), builtin.CasbinMiddleware())),
				Registry:   mw.NewRegistry(),
				AdminPages: adminPages,
			}
			adminhttp.SetupRoutes(p, adminAuthz, false)

			svc := sysconfigservice.NewService(db, nil)
			handle := sysconfighttp.NewAdminHandle(svc, runstat.New(runstat.Deps{
				DB: func() (*gorm.DB, error) { return db, nil },
			}))
			adminPages.GET("/system/diagnostics", mw.PageAuthz("/admin/system/diagnostics"), handle.DiagnosticsPage)
		},
	})
	if err != nil {
		t.Fatalf("初始化测试引擎失败: %v", err)
	}
	t.Cleanup(func() {
		if closeErr := cleanup(); closeErr != nil {
			t.Errorf("清理测试资源失败: %v", closeErr)
		}
	})

	redisAddr, redisSource, err := support.AcquireRedis(t)
	if err != nil {
		t.Fatalf("登录链路需要真实 Redis 会话存储（%s）：%v", redisSource, err)
	}
	if err := support.SetupRedisForTestAt(t, redisAddr); err != nil {
		t.Fatalf("初始化测试 Redis（%s）失败: %v", redisSource, err)
	}

	anon, err := support.SendRequest(engine, support.RequestOptions{Method: http.MethodGet, Path: "/admin/system/diagnostics"})
	if err != nil {
		t.Fatalf("发送匿名请求失败: %v", err)
	}
	if anon.Code != http.StatusUnauthorized {
		t.Fatalf("未登录应 401，实际 %d：%s", anon.Code, anon.Body.String())
	}

	plain := loginDiagSession(t, engine, diagPlainAdmin)
	denied, err := support.SendRequest(engine, support.RequestOptions{
		Method: http.MethodGet, Path: "/admin/system/diagnostics",
		Headers: map[string]string{"Cookie": plain.Cookie},
	})
	if err != nil {
		t.Fatalf("发送普通管理员请求失败: %v", err)
	}
	if denied.Code != http.StatusForbidden {
		t.Fatalf("无策略的普通管理员应 403，实际 %d：%s", denied.Code, denied.Body.String())
	}
	if strings.Contains(denied.Body.String(), "<h2>Runtime</h2>") {
		t.Fatal("403 响应不应渲染诊断页内容")
	}

	super := loginDiagSession(t, engine, support.TestAdminUsername)
	allowed, err := support.SendRequest(engine, support.RequestOptions{
		Method: http.MethodGet, Path: "/admin/system/diagnostics",
		Headers: map[string]string{"Cookie": super.Cookie},
	})
	if err != nil {
		t.Fatalf("发送超管请求失败: %v", err)
	}
	if allowed.Code != http.StatusOK {
		t.Fatalf("超管应 200，实际 %d：%s", allowed.Code, allowed.Body.String())
	}
	body := allowed.Body.String()
	for _, want := range []string{"<h2>Runtime</h2>", "<h2>Database</h2>", "<h2>Cache</h2>", "未启用"} {
		if !strings.Contains(body, want) {
			t.Fatalf("页面缺少 %q：\n%s", want, body)
		}
	}
}

func seedDiagPlainAdmin(t *testing.T, db *gorm.DB) {
	t.Helper()
	hash, err := bcrypt.GenerateFromPassword([]byte(support.TestAdminPassword), bcrypt.MinCost)
	if err != nil {
		t.Fatalf("生成密码哈希失败: %v", err)
	}
	if err := db.Exec("DELETE FROM sys_admin WHERE username = ?", diagPlainAdmin).Error; err != nil {
		t.Fatalf("清理普通管理员失败: %v", err)
	}
	if err := db.Exec("INSERT INTO sys_admin (username, password, status, is_admin) VALUES (?, ?, 1, 0)",
		diagPlainAdmin, string(hash)).Error; err != nil {
		t.Fatalf("写入普通管理员失败: %v", err)
	}
}

func loginDiagSession(t *testing.T, engine *gin.Engine, username string) *support.AdminSession {
	t.Helper()
	sess, err := support.LoginAdminSession(t, engine, username, support.TestAdminPassword)
	if err != nil {
		t.Fatalf("登录 %s 失败: %v", username, err)
	}
	return sess
}
