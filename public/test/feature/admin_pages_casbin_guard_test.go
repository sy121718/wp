package feature

import (
	adminservice "go_wp/internal/module/admin/service"
	"net/http"
	"strconv"
	"strings"
	"testing"

	"go_wp/internal/middleware/adminctx"
	builtin "go_wp/internal/middleware/builtin"
	adminhttp "go_wp/internal/module/admin/http"
	"go_wp/internal/templates"
	"go_wp/pkg/captcha"
	pkgcasbin "go_wp/pkg/casbin"
	mw "go_wp/pkg/middleware"
	"go_wp/pkg/platform"
	pkgvalidate "go_wp/pkg/validate"
	"go_wp/pkg/view"
	text "go_wp/pkg/view/jet"
	"go_wp/public/schema"
	"go_wp/public/test/support"

	"go_wp/pkg/web"
	"golang.org/x/crypto/bcrypt"
	"gorm.io/gorm"
)

const (
	adminPagesPlainAdminUsername = "admin_pages_plain_admin"

	adminPagesProbeAdminUsername = "admin_pages_leak_probe"
	adminPagesProbeAdminEmail    = "admin-pages-leak-probe@example.invalid"

	adminPagesProbeRoleCode = "admin_pages_probe_role"
	adminPagesProbeRoleName = "管理页保护探针角色"
)

type adminPagesTestEnv struct {
	Engine       *web.Router
	DB           *gorm.DB
	SuperAdmin   *support.AdminSession
	PlainAdmin   *support.AdminSession
	PlainAdminID int64
}

func installAdminTestViews(t *testing.T, engine *web.Router) {
	t.Helper()
	prior, strict := text.RoutePort()
	t.Cleanup(func() { text.SetRoutePort(prior, strict) })
	text.InstallRenderScope()
	text.SetRoutePort(engine.URL, false)
	engine.SetRenderer(templates.NewJetHTMLRender("../../../internal/templates", true))
	engine.Use(func(c *web.Ctx) { text.AttachScope(c); c.Next() })
	view.InstallOnRouter(engine)
}

func newAdminPagesTestEnv(t *testing.T) *adminPagesTestEnv {
	t.Helper()

	db := support.NewMigratedPGTestDB(t)
	if db == nil {
		t.Fatal("NewMigratedPGTestDB 返回 nil：没有拿到真实 PostgreSQL 库")
	}

	for _, table := range []string{"sys_admin", "sys_role", "sys_resource", "sys_casbin_rule"} {
		var regclass *string
		if err := db.Raw("SELECT to_regclass(?::text)::text", table).Scan(&regclass).Error; err != nil {
			t.Fatalf("检查表 %s 是否存在失败: %v", table, err)
		}
		if regclass == nil || *regclass == "" {
			t.Fatalf("测试库缺少表 %s：生产迁移未生效", table)
		}
	}

	if err := support.SeedTestAdmin(t, db, support.TestAdminUsername, support.TestAdminPassword); err != nil {
		t.Fatalf("准备测试超管失败: %v", err)
	}

	if err := schema.Apply(db); err != nil {
		t.Fatalf("执行业务权限 seed 失败: %v", err)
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

	hash, err := bcrypt.GenerateFromPassword([]byte(support.TestAdminPassword), bcrypt.MinCost)
	if err != nil {
		t.Fatalf("生成密码哈希失败: %v", err)
	}

	if err := db.Exec("DELETE FROM sys_admin WHERE username = ?", adminPagesPlainAdminUsername).Error; err != nil {
		t.Fatalf("清理普通管理员测试账号失败: %v", err)
	}
	if err := db.Exec(`INSERT INTO sys_admin (username, password, status, is_admin)
		VALUES (?, ?, 1, 0)`, adminPagesPlainAdminUsername, string(hash)).Error; err != nil {
		t.Fatalf("写入普通管理员测试账号失败: %v", err)
	}
	var plainRow struct {
		ID      int64
		IsAdmin int
	}
	if err := db.Raw("SELECT id, is_admin FROM sys_admin WHERE username = ?", adminPagesPlainAdminUsername).
		Scan(&plainRow).Error; err != nil {
		t.Fatalf("读取普通管理员测试账号失败: %v", err)
	}
	if plainRow.ID == 0 {
		t.Fatal("普通管理员测试账号不存在：反例的前提条件不成立")
	}
	if plainRow.IsAdmin != 0 {
		t.Fatalf("普通管理员测试账号的 is_admin 应为 0，got=%d", plainRow.IsAdmin)
	}

	if err := db.Exec(`INSERT INTO sys_admin (username, password, email, status, is_admin)
		VALUES (?, ?, ?, 1, 0)`,
		adminPagesProbeAdminUsername, string(hash), adminPagesProbeAdminEmail).Error; err != nil {
		t.Fatalf("写入探针管理员失败: %v", err)
	}

	if err := db.Exec(`INSERT INTO sys_role (role_code, role_name, status, is_system, sort_order, remark)
		VALUES (?, ?, 1, 0, 0, ?)`,
		adminPagesProbeRoleCode, adminPagesProbeRoleName, "鉴权回归探针").Error; err != nil {
		t.Fatalf("写入探针角色失败: %v", err)
	}

	engine, cleanup, err := support.SetupTestBootstrap(support.BootstrapOptions{
		UseDefaultRoute: false,

		InitComponents: false,
		RouteRegistrar: func(engine *web.Router) {

			installAdminTestViews(t, engine)
			if err := pkgvalidate.RegisterCustomRules(); err != nil {
				t.Fatalf("注册自定义校验规则失败: %v", err)
			}

			api := engine.Group("/api")
			api.Group("").Page().GET("/captcha", captcha.HTTPServe)

			adminAuthzSvc := adminservice.NewService(db)
			adminPages := engine.Group("/admin",

				mw.SessionAuthMiddleware(), builtin.CSRFMiddleware(),
				adminctx.Navigation(adminAuthzSvc)).Page()
			p := &platform.Platform{
				Router: engine, BaseAPI: api, AdminPages: adminPages,
				API: api.Group("", mw.SessionAuthMiddleware(), builtin.CSRFMiddleware(), mw.CasbinMiddleware()),
			}
			adminhttp.SetupRoutes(p, adminAuthzSvc, false)
			if err := adminPages.BindViews(); err != nil {
				t.Fatal(err)
			}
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
		t.Fatalf("登录链路需要真实 Redis 会话存储，本地与容器两级都不可用: %v", err)
	}
	if err := support.SetupRedisForTestAt(t, redisAddr); err != nil {
		t.Fatalf("初始化测试 Redis（%s，来源 %s）失败: %v", redisAddr, redisSource, err)
	}

	return &adminPagesTestEnv{
		Engine:       engine,
		DB:           db,
		SuperAdmin:   adminPagesRequireLogin(t, engine, support.TestAdminUsername, "超管"),
		PlainAdmin:   adminPagesRequireLogin(t, engine, adminPagesPlainAdminUsername, "普通管理员"),
		PlainAdminID: plainRow.ID,
	}
}

func adminPagesRequireLogin(t *testing.T, engine *web.Router, username, label string) *support.AdminSession {
	t.Helper()

	sess, err := support.LoginAdminSession(t, engine, username, support.TestAdminPassword)
	if err != nil {
		t.Fatalf("%s（%s）登录失败: %v", label, username, err)
	}
	if sess.Cookie == "" || sess.CSRFToken == "" {
		t.Fatalf("%s（%s）登录未拿到完整会话：cookie=%q csrf_token=%q",
			label, username, sess.Cookie, sess.CSRFToken)
	}
	return sess
}

func TestAdminPagesSuperAdminCanOpenRolesPage(t *testing.T) {
	env := newAdminPagesTestEnv(t)

	recorder, err := support.SendRequest(env.Engine, support.RequestOptions{
		Method: http.MethodGet,
		Path:   "/admin/roles",
		Headers: map[string]string{
			"Cookie": env.SuperAdmin.Cookie,
			"Accept": "text/html,application/xhtml+xml",
		},
	})
	if err != nil {
		t.Fatalf("发送请求失败: %v", err)
	}
	body := recorder.Body.String()

	if recorder.Code != http.StatusOK {
		t.Fatalf("超管访问 /admin/roles 应 200: got=%d body=%s", recorder.Code, body)
	}
	if !strings.Contains(body, "</html>") {
		t.Fatalf("页面未完整渲染（缺 </html>，模板中途中断）: %s", body)
	}
	if !strings.Contains(body, adminPagesProbeRoleName) {
		t.Fatalf("角色列表未渲染出库里的角色名 %q：页面没拿到 RoleList 数据（body=%s）",
			adminPagesProbeRoleName, body)
	}
	if !strings.Contains(body, adminPagesProbeRoleCode) {
		t.Fatalf("角色列表未渲染出角色编码 %q（body=%s）", adminPagesProbeRoleCode, body)
	}
	if strings.Contains(body, "无权限访问") {
		t.Fatalf("超管被 Casbin 拒绝：/admin/roles 的超管策略缺失（seed 031/050 未生效？）: %s", body)
	}
}

func TestAdminPagesReadOnlyPageForbiddenWithoutPolicy(t *testing.T) {
	env := newAdminPagesTestEnv(t)

	subject := strconv.FormatInt(env.PlainAdminID, 10)
	var policyCount int64
	if err := env.DB.Raw(`SELECT count(*) FROM sys_casbin_rule
		WHERE ptype = 'p' AND v0 = ? AND v1 = '/admin/administrators'`, subject).
		Scan(&policyCount).Error; err != nil {
		t.Fatalf("查询普通管理员的 /admin/administrators 策略失败: %v", err)
	}
	if policyCount != 0 {
		t.Fatalf("反例前提不成立：普通管理员（id=%s）已有 %d 条 /admin/administrators 策略", subject, policyCount)
	}

	profileRecorder, err := support.SendRequest(env.Engine, support.RequestOptions{
		Method:  http.MethodGet,
		Path:    "/api/admin/profile",
		Headers: map[string]string{"Cookie": env.PlainAdmin.Cookie},
	})
	if err != nil {
		t.Fatalf("发送 /api/admin/profile 请求失败: %v", err)
	}
	if profileRecorder.Code != http.StatusOK {
		t.Fatalf("普通管理员会话应有效（/api/admin/profile 期望 200）: got=%d body=%s",
			profileRecorder.Code, profileRecorder.Body.String())
	}

	recorder, err := support.SendRequest(env.Engine, support.RequestOptions{
		Method: http.MethodGet,
		Path:   "/admin/administrators",
		Headers: map[string]string{
			"Cookie": env.PlainAdmin.Cookie,
			"Accept": "text/html,application/xhtml+xml",
		},
	})
	if err != nil {
		t.Fatalf("发送请求失败: %v", err)
	}
	body := recorder.Body.String()

	if recorder.Code != http.StatusForbidden {
		t.Fatalf("无策略的普通管理员访问 /admin/administrators 应 403 拒绝: got=%d want=%d body=%s",
			recorder.Code, http.StatusForbidden, body)
	}
	t.Logf("无策略时 /admin/administrators 的 403 响应体: %s", body)

	if !strings.Contains(body, "</html>") {
		t.Fatalf("页面 GET 的 403 应按 HTML 错误页输出: %s", body)
	}
	for _, leaked := range []string{
		adminPagesProbeAdminUsername,
		adminPagesProbeAdminEmail,
		support.TestAdminUsername,
		`<table class="data-table">`,
	} {
		if strings.Contains(body, leaked) {
			t.Fatalf("403 响应里出现了 %q —— 管理员列表页被渲染了（用户名/邮箱泄漏）: %s", leaked, body)
		}
	}

	if err := env.DB.Exec(`INSERT INTO sys_casbin_rule (ptype, v0, v1, v2, v3)
		VALUES ('p', ?, '/admin/administrators', 'GET', 'admin:list')
		ON CONFLICT (ptype, v0, v1, v2, v3, v4, v5) DO NOTHING`, subject).Error; err != nil {
		t.Fatalf("补写 /admin/administrators 策略失败: %v", err)
	}
	if err := pkgcasbin.ReloadPolicy(); err != nil {
		t.Fatalf("重载 Casbin 策略失败: %v", err)
	}

	allowed, err := support.SendRequest(env.Engine, support.RequestOptions{
		Method: http.MethodGet,
		Path:   "/admin/administrators",
		Headers: map[string]string{
			"Cookie": env.PlainAdmin.Cookie,
			"Accept": "text/html,application/xhtml+xml",
		},
	})
	if err != nil {
		t.Fatalf("发送请求失败: %v", err)
	}
	allowedBody := allowed.Body.String()
	if allowed.Code != http.StatusOK {
		t.Fatalf("补上 /admin/administrators 策略后应放行（说明 403 由该策略决定）: got=%d body=%s",
			allowed.Code, allowedBody)
	}
	for _, visible := range []string{adminPagesProbeAdminUsername, adminPagesProbeAdminEmail} {
		if !strings.Contains(allowedBody, visible) {
			t.Fatalf("放行后管理员列表页应渲染出 %q（否则上面的 403「没泄漏」是无意义的）: body=%s",
				visible, allowedBody)
		}
	}

	// 列表可读不等于能打开写抽屉或提交表单。用同一会话和 CSRF 令牌验证拒绝与放行。
	check := func(method, path string, status int) {
		t.Helper()
		rec, err := support.SendRequest(env.Engine, support.RequestOptions{
			Method: method, Path: path, Headers: map[string]string{
				"Cookie": env.PlainAdmin.Cookie, "X-CSRF-Token": env.PlainAdmin.CSRFToken,
				"Content-Type": "application/x-www-form-urlencoded",
			},
		})
		if err != nil {
			t.Fatal(err)
		}
		if rec.Code != status || (method == http.MethodPost && rec.Header().Get("X-UI-Action") != "1") {
			t.Fatalf("%s %s 期望 %d，实际 %d headers=%v body=%s", method, path, status, rec.Code, rec.Header(), rec.Body.String())
		}
	}
	for _, path := range []string{"/admin/administrators/new", "/admin/administrators/edit?id=1", "/api/admin/detail?id=1"} {
		check(http.MethodGet, path, http.StatusForbidden)
	}
	for _, action := range []string{"create", "update", "delete", "bulk-delete"} {
		check(http.MethodPost, "/admin/administrators/"+action, http.StatusForbidden)
	}
	if err := env.DB.Exec(`INSERT INTO sys_casbin_rule (ptype,v0,v1,v2,v3)
		VALUES ('p', ?, '/admin/administrators/create', 'POST', 'admin:create')`, subject).Error; err != nil {
		t.Fatal(err)
	}
	if err := pkgcasbin.ReloadPolicy(); err != nil {
		t.Fatal(err)
	}
	check(http.MethodGet, "/admin/administrators/new", http.StatusOK)
	// 空表单进入 DTO 校验后才会返回 400，不应再被权限或 CSRF 拦下。
	check(http.MethodPost, "/admin/administrators/create", http.StatusBadRequest)
	check(http.MethodPost, "/admin/administrators/bulk-delete", http.StatusForbidden)
}
