package feature

import (
	"context"
	"go_wp/internal/middleware/adminctx"
	builtin "go_wp/internal/middleware/builtin"
	admincontract "go_wp/internal/module/admin/contract"
	adminhttp "go_wp/internal/module/admin/inbound/http"
	adminservice "go_wp/internal/module/admin/service"
	blockservice "go_wp/internal/module/block/service"
	navigationenums "go_wp/internal/module/navigation/enums"
	navigationhttp "go_wp/internal/module/navigation/inbound/http"
	navigationservice "go_wp/internal/module/navigation/service"
	projectdto "go_wp/internal/module/project/dto"
	projectservice "go_wp/internal/module/project/service"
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

	"go_wp/internal/templates"
	"go_wp/pkg/web"
	"golang.org/x/crypto/bcrypt"
	"gorm.io/gorm"
)

const navTranslationAuthzPlainAdmin = "nav-tr-authz-plain"

const navTranslationWriteAPIPath = "/api/navigation/translations"

const navTranslationWritePermission = "navigation:translate"

type navTranslationAuthzEnv struct {
	Engine    *web.Router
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
		UseDefaultRoute: false,

		InitComponents: false,
		RouteRegistrar: func(engine *web.Router) {
			engine.SetRenderer(templates.NewJetHTMLRender("../../../../internal/templates", true))
			// 生产装配在基础层挂请求取词与成功出口；缺了它们成功/失败片段都会渲染失败。
			pageview.SetAdminPort(pageview.AdminPort{
				CanAccess: func(_ *web.Ctx, _ string, _ string) bool { return true },
				Resource: func(c *web.Ctx, path, method string) *pageview.Resource {
					label, ok := adminctx.ResourceLabel(c, path, method)
					if !ok {
						return nil
					}
					return &pageview.Resource{Title: label.Title, TitleKey: label.TitleKey, Icon: label.Icon}
				},
			})
			t.Cleanup(func() { pageview.SetAdminPort(pageview.AdminPort{}) })
			pageview.InstallOnRouter(engine)
			engine.Use(pageview.UseSuccess(pageview.NewSuccessWriter()))
			engine.Use(func(c *web.Ctx) { text.AttachScope(c); c.Next() })

			api := engine.Group("/api")
			api.GET("/captcha", captcha.HTTPServe)
			adminAuthz := adminservice.NewService(db)

			adminPages := engine.Group("/admin",
				mw.SessionAuthMiddleware(), builtin.CSRFMiddleware(),
				adminctx.Navigation(adminAuthz))

			authorizedAPI := api.Group("", mw.SessionAuthMiddleware(), builtin.CSRFMiddleware(), mw.CasbinMiddleware()).WithMeta(mw.RouteAuthzMetaKey, mw.AuthzTarget{})

			p := &platform.Platform{Router: engine, BaseAPI: api, API: authorizedAPI,
				AdminPages: adminPages}
			adminhttp.SetupRoutes(p, adminAuthz, false)

			navImpl = navigationservice.NewService(db, projects)
			navImpl.Link(navigationservice.NavigationLinkDeps{Sites: projectservice.NewSiteService(db, nil)})
			navSvc = navImpl
			navHandle = navigationhttp.NewHandle(navSvc)

			blocks := blockservice.NewService(db, projects, nil)
			navPage := navigationhttp.NewPageHandle(navSvc, projects, projectservice.NewSiteService(db, nil), blocks)
			adminPages.GET("/navigations", mw.PageAuthz("/api/navigation/list"), navPage.NavigationsPage)
			adminPages.GET("/navigations/new", mw.CasbinMiddlewareForPathAs("/api/navigation/create", http.MethodPost),
				navPage.NavigationNewPage)
			adminPages.GET("/navigations/edit", mw.CasbinMiddlewareForPathAs("/api/navigation/update", http.MethodPost),
				navPage.NavigationEditPage)
			adminPages.Group("").SuccessFragment().POST("/navigations/panel", mw.CasbinMiddlewareForPath("/api/navigation/update"),
				navPage.PanelSet).OnSuccess(navigationenums.ActionDone, "操作已完成")
			adminPages.Group("").Fragment().POST("/navigations/panel/create", mw.CasbinMiddlewareForPath("/api/block/create"),
				navPage.PanelCreate)
			adminPages.Group("").SuccessFragment().POST("/navigations/update", mw.CasbinMiddlewareForPath("/api/navigation/update"),
				navPage.NavigationUpdate).OnSuccess(navigationenums.ActionDone, "操作已完成")
			if err := adminPages.Group("/navigations").BindViews(); err != nil {
				t.Fatalf("BindViews 失败: %v", err)
			}

			ng := authorizedAPI.Group("/navigation")
			ng.POST("/create", navHandle.Create)
			ng.POST("/update", navHandle.Update)
			ng.POST("/move", navHandle.Move)
			ng.POST("/sources", navHandle.CreateFromSource)
			ng.JSON().GET("/get", navHandle.Get).OnSuccess(navigationenums.MsgDetailSuccess)
			ng.GET("/list", navHandle.List).JSON().OnSuccess(navigationenums.MsgListSuccess)
			ng.POST("/delete", navHandle.Delete)
			ng.POST("/delete-bulk", navHandle.DeleteBulk)

			// 列表的行操作从已注册写路由读取资源名称，和生产装配一样在路由注册完成后建立索引。
			var routes []admincontract.ResourceRoute
			for _, path := range []string{"/api/navigation/move", navDeleteAPIPath} {
				if _, ok := engine.RouteMeta(http.MethodPost, path, mw.RouteAuthzMetaKey); !ok {
					t.Fatalf("缺少已授权的导航操作 %s", path)
				}
				routes = append(routes, admincontract.ResourceRoute{Path: path, Method: http.MethodPost, APIPath: path, APIMethod: http.MethodPost})
			}
			adminAuthz.SetResourceRoutes(routes)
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

func navTranslationAuthzLogin(t *testing.T, engine *web.Router, username, label string) *support.AdminSession {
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
