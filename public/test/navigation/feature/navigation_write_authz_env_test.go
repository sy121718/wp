package feature

import (
	"context"
	"go_wp/internal/middleware/adminctx"
	builtin "go_wp/internal/middleware/builtin"
	adminhttp "go_wp/internal/module/admin/inbound/http"
	adminservice "go_wp/internal/module/admin/service"
	blockservice "go_wp/internal/module/block/service"
	navigationhttp "go_wp/internal/module/navigation/inbound/http"
	navigationservice "go_wp/internal/module/navigation/service"
	projectdto "go_wp/internal/module/project/dto"
	projectservice "go_wp/internal/module/project/service"
	"go_wp/internal/templates"
	"go_wp/pkg/captcha"
	pkgcasbin "go_wp/pkg/casbin"
	"go_wp/pkg/i18n"
	json "go_wp/pkg/jsonx"
	mw "go_wp/pkg/middleware"
	"go_wp/pkg/platform"
	pageview "go_wp/pkg/view"
	text "go_wp/pkg/view/jet"
	"go_wp/public/schema"
	"go_wp/public/test/support"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"golang.org/x/crypto/bcrypt"
	"gorm.io/gorm"
)

const navTranslationAuthzPlainAdmin = "nav-tr-authz-plain"

const navTranslationWriteAPIPath = "/api/navigation/translations"

const navTranslationWritePermission = "navigation:translate"

type navTranslationAuthzEnv struct {
	Engine    *gin.Engine
	DB        *gorm.DB
	Super     *support.AdminSession
	Plain     *support.AdminSession
	PlainID   int64
	ProjectID string
	NavSvc    *navigationservice.Service

	Ports navWritePortFixture
}

func newNavTranslationAuthzEnv(t *testing.T) *navTranslationAuthzEnv {
	t.Helper()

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
	// schema.Apply 只写库、不刷新 i18n 进程缓存；不注入的话取词一律落兜底。
	injectNavigationFeatureWords(t, db)
	if err := pkgcasbin.InitCasbin(db); err != nil {
		t.Fatalf("初始化 Casbin 失败: %v", err)
	}
	t.Cleanup(func() {
		if err := pkgcasbin.Close(); err != nil {
			t.Errorf("关闭 Casbin 失败: %v", err)
		}
		_ = captcha.Close()
	})

	plainID := navTranslationAuthzSeedPlainAdmin(t, db)

	projects := projectservice.NewService(db)
	project, err := projects.Create(context.Background(), &projectdto.CreateReq{Name: "导航译文保存鉴权测试工程"})
	if err != nil {
		t.Fatalf("创建测试工程失败: %v", err)
	}

	var navSvc *navigationservice.Service

	var navImpl *navigationservice.Service

	var ports navWritePortFixture
	var navHandle *navigationhttp.Handle
	engine, cleanup, err := support.SetupTestBootstrap(support.BootstrapOptions{
		GinMode:         gin.TestMode,
		UseDefaultRoute: false,

		InitComponents: false,
		RouteRegistrar: func(engine *gin.Engine) {

			engine.HTMLRender = templates.NewJetHTMLRender("../../../../internal/templates", true)
			// 生产装配在基础层挂请求取词与成功出口；缺了它们成功/失败片段都会渲染失败。
			engine.Use(pageview.FailureMiddleware(pageview.RenderFailure))
			engine.Use(pageview.UseSuccess(pageview.NewSuccessWriter()))
			engine.Use(func(c *gin.Context) { text.AttachScope(c); c.Next() })

			api := engine.Group("/api")
			mw.NewRouteGroupIn(mw.NewRegistry(), api).GET("/captcha", captcha.HTTPServe)
			adminAuthz := adminservice.NewService(db)

			adminPages := engine.Group("/admin",
				builtin.SessionAuthMiddleware(), builtin.CSRFMiddleware(),
				adminctx.PermContextMiddleware(adminAuthz))

			authorizedAPI := mw.NewRouteGroup(
				api.Group("", builtin.SessionAuthMiddleware(), builtin.CSRFMiddleware(), builtin.CasbinMiddleware()))

			p := &platform.Platform{Router: engine, BaseAPI: api, API: authorizedAPI,
				Registry: mw.NewRegistry(), AdminPages: adminPages}
			adminhttp.SetupRoutes(p, adminAuthz, false)

			navImpl = navigationservice.NewService(db, projects)
			navSvc = navImpl
			navHandle = navigationhttp.NewHandle(navSvc)

			blocks := blockservice.NewService(db, projects, nil)
			navPage := navigationhttp.NewNavigationPageHandle(navSvc, projects, blocks)
			adminPages.GET("/navigations", mw.PageAuthz("/api/navigation/list"), navPage.NavigationsPage)
			adminPages.GET("/navigations/new", builtin.CasbinMiddlewareForPathAs("/api/navigation/create", http.MethodPost),
				navPage.NavigationNewPage)
			adminPages.GET("/navigations/edit", builtin.CasbinMiddlewareForPathAs("/api/navigation/update", http.MethodPost),
				navPage.NavigationEditPage)
			adminPages.POST("/navigations/panel", builtin.CasbinMiddlewareForPath("/api/navigation/update"),
				pageview.HTMLFragment, navPage.PanelSet)
			adminPages.POST("/navigations/panel/create", builtin.CasbinMiddlewareForPath("/api/block/create"),
				pageview.HTMLFragment, navPage.PanelCreate)
			adminPages.POST("/navigations/update", builtin.CasbinMiddlewareForPath("/api/navigation/update"),
				pageview.HTMLFragment, navPage.NavigationUpdate)


			ng := authorizedAPI.Group("/navigation")
			ng.POST("/create", pageview.HTMLFragment, navHandle.Create)
			ng.POST("/update", pageview.HTMLFragment, navHandle.Update)
			ng.POST("/move", pageview.HTMLFragment, navHandle.Move)
			ng.POST("/sources", pageview.HTMLFragment, navHandle.CreateFromSource)
			ng.GET("/get", navHandle.Get)
			ng.GET("/list", navHandle.List)
			ng.POST("/delete", pageview.HTMLFragment, navHandle.Delete)
			ng.POST("/delete-bulk", pageview.HTMLFragment, navHandle.DeleteBulk)

			ports = attachNavWritePorts(t, navImpl, db, projects)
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

	env := &navTranslationAuthzEnv{
		Engine:    engine,
		DB:        db,
		Super:     navTranslationAuthzLogin(t, engine, support.TestAdminUsername, "超管"),
		Plain:     navTranslationAuthzLogin(t, engine, navTranslationAuthzPlainAdmin, "普通管理员"),
		PlainID:   plainID,
		ProjectID: project.ID,
		NavSvc:    navSvc,
		Ports:     ports,
	}

	addNavItem(t, navSvc, env.ProjectID, "首页", "/", nil, "self")
	return env
}

func navTranslationAuthzSeedPlainAdmin(t *testing.T, db *gorm.DB) int64 {
	t.Helper()
	hash, err := bcrypt.GenerateFromPassword([]byte(support.TestAdminPassword), bcrypt.MinCost)
	if err != nil {
		t.Fatalf("生成密码哈希失败: %v", err)
	}

	if err := db.Exec("DELETE FROM sys_admin WHERE username = ?", navTranslationAuthzPlainAdmin).Error; err != nil {
		t.Fatalf("清理普通管理员测试账号失败: %v", err)
	}
	if err := db.Exec(`INSERT INTO sys_admin (username, password, status, is_admin)
		VALUES (?, ?, 1, 0)`, navTranslationAuthzPlainAdmin, string(hash)).Error; err != nil {
		t.Fatalf("写入普通管理员测试账号失败: %v", err)
	}
	var row struct {
		ID      int64
		IsAdmin int
	}
	if err := db.Raw("SELECT id, is_admin FROM sys_admin WHERE username = ?", navTranslationAuthzPlainAdmin).
		Scan(&row).Error; err != nil {
		t.Fatalf("读取普通管理员测试账号失败: %v", err)
	}
	if row.ID == 0 || row.IsAdmin != 0 {
		t.Fatalf("普通管理员测试账号前置不成立: id=%d is_admin=%d", row.ID, row.IsAdmin)
	}
	return row.ID
}

func navTranslationAuthzLogin(t *testing.T, engine *gin.Engine, username, label string) *support.AdminSession {
	t.Helper()
	sess, err := support.LoginAdminSession(t, engine, username, support.TestAdminPassword)
	if err != nil {
		t.Fatalf("%s（%s）登录失败: %v", label, username, err)
	}
	if sess.Cookie == "" || sess.CSRFToken == "" {
		t.Fatalf("%s（%s）登录未拿到完整会话：cookie=%q csrf_token=%q", label, username, sess.Cookie, sess.CSRFToken)
	}
	return sess
}

func navTranslationAuthzPost(t *testing.T, env *navTranslationAuthzEnv, sess *support.AdminSession,
	path string, payload map[string]interface{}, withCSRF bool) *httptest.ResponseRecorder {
	t.Helper()
	raw, err := json.Marshal(payload)
	if err != nil {
		t.Fatalf("序列化 %s 的请求体失败: %v", path, err)
	}
	headers := map[string]string{
		"Cookie":       sess.Cookie,
		"Content-Type": "application/json",
	}
	if withCSRF {
		headers["X-CSRF-Token"] = sess.CSRFToken
	}
	recorder, err := support.SendRequest(env.Engine, support.RequestOptions{
		Method: http.MethodPost, Path: path, Headers: headers, RawBody: raw,
	})
	if err != nil {
		t.Fatalf("发送 POST %s 失败: %v", path, err)
	}
	return recorder
}


// injectNavigationFeatureWords 把生产种子写进库的词条刷新进 i18n 进程缓存。
func injectNavigationFeatureWords(t *testing.T, db *gorm.DB) {
	t.Helper()
	var rows []struct {
		ItemKey string `gorm:"column:item_key"`
		Lang    string
		Value   string `gorm:"column:value"`
	}
	if err := db.Table("sys_i18n").Select("item_key, lang, item_value AS value").
		Where("status = ?", 1).Scan(&rows).Error; err != nil {
		t.Fatalf("读取词条失败：%v", err)
	}
	words := make(map[string]map[string]string, len(rows))
	for _, r := range rows {
		if words[r.ItemKey] == nil {
			words[r.ItemKey] = map[string]string{}
		}
		words[r.ItemKey][r.Lang] = r.Value
	}
	i18n.InjectForTest(words, nil)
	t.Cleanup(func() { i18n.InjectForTest(nil, nil) })
}
