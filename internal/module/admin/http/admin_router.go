package adminhttp

import (
	adminenums "go_wp/internal/module/admin/enums"
	"net/http"
	"time"

	"go_wp/internal/middleware/builtin"
	admincontract "go_wp/internal/module/admin/contract"
	adminservice "go_wp/internal/module/admin/service"
	admintasks "go_wp/internal/module/admin/tasks"
	"go_wp/pkg/lifecycle"
	mw "go_wp/pkg/middleware"
	"go_wp/pkg/platform"
	"go_wp/pkg/web"
)

const (
	loginRateLimit  = 10
	loginRateWindow = time.Minute

	adminErrScene = "admin"

	// 系统实体表单共用一份成功结论；Next 决定回哪个列表。
)

// Handle 是 admin 各业务域的控制器集合：页面与写端点共享同一批服务契约。
type Handle struct {
	turnstileKey      string
	turnstileAdaptive bool
	otpRequired       bool
	admin             admincontract.AdminService
	role              admincontract.RoleService
	menu              admincontract.MenuService
	rule              admincontract.RuleService
	audit             auditReader
	homePrefs         admincontract.HomePrefPort
}

func NewHandle(svc *adminservice.Service) *Handle {
	key, adaptive, otp := svc.LoginRequirements()
	return &Handle{
		turnstileKey:      key,
		turnstileAdaptive: adaptive,
		otpRequired:       otp,
		admin:             svc,
		role:              svc,
		menu:              svc,
		rule:              svc,
		audit:             svc,
		homePrefs:         svc,
	}
}

func NewHandleWithDeps(
	admin admincontract.AdminService,
	role admincontract.RoleService,
	menu admincontract.MenuService,
	rule admincontract.RuleService,
) *Handle {
	return &Handle{admin: admin, role: role, menu: menu, rule: rule}
}

// SetupRoutes 是 admin 模块唯一的装配入口：API、后台页面、登录页与调试入口都从这里挂。
// 权限码不在代码里声明，由数据库数据决定。
func SetupRoutes(p *platform.Platform, svc *adminservice.Service, devMode bool) {
	if p == nil || svc == nil {
		return
	}
	h := NewHandle(svc)
	admin := p.BaseAPI.Group("/admin").JSON().Scene(adminErrScene)

	admin.POST("/login",
		AuditMiddleware(svc),
		mw.RequestRateLimitMiddleware(loginRateLimit, loginRateWindow),
		h.AdminLogin).OnSuccess(adminenums.MsgSuccess)

	auth := admin.Group("")
	auth.Use(
		mw.SessionAuthMiddleware(),
		builtin.CSRFMiddleware(),
		builtin.DataRuleContextMiddleware(),
		AuditMiddleware(svc),
	)
	{
		auth.POST("/logout", h.AdminLogout).OnSuccess(adminenums.MsgLogoutSuccess)
		auth.GET("/profile", h.AdminProfile)
	}

	authorized := admin.WithMeta(mw.RouteAuthzMetaKey, mw.AuthzTarget{})
	authorized.Use(
		mw.SessionAuthMiddleware(),
		builtin.CSRFMiddleware(),
		mw.CasbinMiddleware(),
		builtin.DataRuleContextMiddleware(),
		AuditMiddleware(svc),
	)
	{
		authorized.GET("/detail", h.AdminDetail)
		authorized.SuccessFragment().Scene("admin.write").POST("/role/save", h.AdminRoleSave)
		authorized.SuccessFragment().Scene("admin.write").POST("/menu/save", h.AdminMenuSave)
	}

	protected := p.BaseAPI.Group("",
		mw.SessionAuthMiddleware(),
		builtin.CSRFMiddleware(),
		mw.CasbinMiddleware(),
		AuditMiddleware(svc),
	).JSON().Scene(adminErrScene).WithMeta(mw.RouteAuthzMetaKey, mw.AuthzTarget{})

	role := protected.Group("/role")
	role.GET("/detail", h.RoleDetail)
	role.SuccessFragment().Scene("admin.write").POST("/menu/save", h.RoleMenuSave)
	role.GET("/user/list", h.RoleUserList)
	role.POST("/user/save", h.RoleUserSave).OnSuccess(adminenums.MsgSuccess)

	menu := protected.Group("/menu")
	menu.GET("/tree", h.MenuTree)
	menu.GET("/detail", h.MenuDetail)

	datarule := protected.Group("/datarule")
	datarule.GET("/detail", h.RuleDetail)
	datarule.GET("/schema/list", h.RuleSchemaList)
	datarule.GET("/schema/detail", h.RuleSchemaDetail)
	datarule.GET("/assignment/list", h.RuleAssignmentList)
	datarule.POST("/assignment/save", h.RuleAssignmentSave).OnSuccess(adminenums.MsgSuccess)

	setupAdminPages(p.AdminPages, h)
	p.Router.Page().Scene(adminErrScene).GET("/admin/login", web.NoStore, h.AdminLoginPage)
	if AdminDevLoginEnabled() {
		p.Router.Scene(adminErrScene).GET("/admin/dev-login", h.DevLogin)
	}
}

// setupAdminPages 挂载后台页面与页面写端点；它只由 SetupRoutes 调用。
func setupAdminPages(adminPages *web.Router, h *Handle) {
	if adminPages == nil || h == nil {
		return
	}
	adminPages = adminPages.Scene(adminErrScene)

	adminPages.GET("/my/profile", mw.PageAuthz("/admin/my/profile"), h.MyProfilePage).Name("admin.system.myProfile")
	adminPages.Scene("admin.write").POST("/my/profile/update", mw.CasbinMiddlewareForPath("/admin/my/profile/update"), h.MyProfileUpdate).Name("admin.system.myProfileUpdate")
	adminPages.Scene("admin.write").POST("/my/home-pref", mw.CasbinMiddlewareForPath("/admin/my/profile/update"), h.MyHomePrefUpdate).Name("admin.system.myHomePref")

	adminPages.GET("/my/password", mw.PageAuthz("/admin/my/password"), h.MyPasswordPage).Name("admin.system.myPassword")
	adminPages.Scene("admin.write").POST("/my/password/update", mw.CasbinMiddlewareForPath("/admin/my/password/update"), h.MyPasswordUpdate).Name("admin.system.myPasswordUpdate")

	// 登出只认会话与 CSRF，不挂后台权限：任何已登录管理员都能退出。
	adminPages.SuccessFragment().POST("/logout", h.AdminLogoutFragment).Name("admin.system.logout")

	// 列表和写操作按自身路由授权。抽屉和批量入口复用对应动作，均在授权后再加载数据范围。
	dataScope := builtin.DataRuleContextMiddleware()
	protected := adminPages.Group("", mw.CasbinMiddleware()).WithMeta(mw.RouteAuthzMetaKey, mw.AuthzTarget{})
	accounts := protected.Group("/administrators", dataScope)
	accounts.GET("", h.AdministratorsPage).Name("admin.system.administrators")
	accounts.POST("/create", h.AdministratorsCreate).Name("admin.system.administratorsCreate")
	accounts.POST("/update", h.AdministratorsUpdate).Name("admin.system.administratorsUpdate")
	accounts.POST("/delete", h.AdministratorsDelete).Name("admin.system.administratorsDelete")

	adminPages.GET("/administrators/new", mw.PageAuthzAs("/admin/administrators/create", http.MethodPost),
		dataScope, h.AdministratorsNewDrawer).Fragment().Name("admin.system.administratorsNew")
	adminPages.GET("/administrators/edit", mw.PageAuthzAs("/admin/administrators/update", http.MethodPost),
		dataScope, h.AdministratorsEditDrawer).Fragment().Name("admin.system.administratorsEdit")
	adminPages.POST("/administrators/bulk-delete", mw.CasbinMiddlewareForPath("/admin/administrators/delete"),
		dataScope, h.AdministratorsDelete).Name("admin.system.administratorsBulkDelete")

	privatePages := adminPages.Group("", web.NoStore)
	privatePages.Fragment().Scene("admin.drawer").GET("/administrators/roles/drawer", mw.RouteAuthz(),
		dataScope, h.AdministratorRolesDrawer).Name("admin.system.administratorsRolesDrawer")

	privatePages.Fragment().Scene("admin.drawer").GET("/administrators/menus/drawer", mw.RouteAuthz(),
		dataScope, h.AdministratorMenusDrawer).Name("admin.system.administratorsMenusDrawer")

	roles := protected.Group("/roles")
	roles.GET("", h.RolesPage).Name("admin.system.roles")
	roles.POST("/create", h.RolesCreate).Name("admin.system.rolesCreate")
	roles.POST("/update", h.RolesUpdate).Name("admin.system.rolesUpdate")
	roles.POST("/delete", h.RolesDelete).Name("admin.system.rolesDelete")
	adminPages.GET("/roles/new", mw.PageAuthzAs("/admin/roles/create", http.MethodPost),
		h.RolesNewDrawer).Fragment().Name("admin.system.rolesNew")
	adminPages.Scene("admin.roleEdit").GET("/roles/edit", mw.PageAuthzAs("/admin/roles/update", http.MethodPost),
		h.RolesEditDrawer).Fragment().Name("admin.system.rolesEdit")
	adminPages.POST("/roles/bulk-delete", mw.CasbinMiddlewareForPath("/admin/roles/delete"),
		h.RolesDelete).Name("admin.system.rolesBulkDelete")

	privatePages.Fragment().Scene("admin.rolePermissions").GET("/roles/permissions/drawer", mw.RouteAuthz(),
		h.RolePermissionsDrawer).Name("admin.system.rolesPermissionsDrawer")

	mw.GuardPage(privatePages.GET("/menus", h.MenusPage).Page().Name("admin.system.menus"), "/api/menu/tree")
	menus := protected.Group("/menus")
	menus.POST("/create", h.MenusCreate).Name("admin.system.menusCreate")
	menus.POST("/update", h.MenusUpdate).Name("admin.system.menusUpdate")
	menus.POST("/delete", h.MenusDelete).Name("admin.system.menusDelete")
	privatePages.GET("/menus/new", mw.PageAuthzAs("/admin/menus/create", http.MethodPost),
		h.MenusNewDrawer).Fragment().Name("admin.system.menusNew")
	privatePages.GET("/menus/edit", mw.PageAuthzAs("/admin/menus/update", http.MethodPost),
		h.MenusEditDrawer).Fragment().Name("admin.system.menusEdit")
	adminPages.POST("/menus/bulk-delete", mw.CasbinMiddlewareForPath("/admin/menus/delete"),
		h.MenusDelete).Name("admin.system.menusBulkDelete")

	datarules := protected.Group("/datarules")
	datarules.GET("", h.DatarulesPage).Name("admin.system.datarules")
	datarules.POST("/create", h.DatarulesCreate).Name("admin.system.datarulesCreate")
	datarules.POST("/update", h.DatarulesUpdate).Name("admin.system.datarulesUpdate")
	datarules.POST("/delete", h.DatarulesDelete).Name("admin.system.datarulesDelete")
	adminPages.Scene("admin.datarule").GET("/datarules/new", mw.PageAuthzAs("/admin/datarules/create", http.MethodPost),
		h.DatarulesNewDrawer).Fragment().Name("admin.system.datarulesNew")
	adminPages.Scene("admin.datarule").GET("/datarules/edit", mw.PageAuthzAs("/admin/datarules/update", http.MethodPost),
		h.DatarulesEditDrawer).Fragment().Name("admin.system.datarulesEdit")
	adminPages.POST("/datarules/bulk-delete", mw.CasbinMiddlewareForPath("/admin/datarules/delete"),
		h.DatarulesDelete).Name("admin.system.datarulesBulkDelete")

	// 语言切换只改当前登录管理员自己的语言 cookie 并回到原页，不读任何业务数据，
	// 已由 adminPages 组校验后台登录态，不绑定管理员列表权限，避免普通角色 403。
	adminPages.GET("/lang", AdminLangSwitch).Name("admin.system.lang")

	// 统一操作与审计日志页（管理 → 操作日志）
	adminPages.GET("/system/audit-logs", mw.PageAuthz("/admin/system/audit-logs"), h.AuditLogsPage).Name("admin.system.auditLogs")
	adminPages.Scene("audit_export").Stream().GET("/system/audit-logs/export", web.NoStore, mw.CasbinMiddlewareForPathAs("/admin/system/audit-logs", http.MethodGet), h.AuditLogsExport).Name("admin.system.auditLogsExport")
}

// AdminDeps 是 admin 模块构造与挂载所需的依赖。
type AdminDeps struct {
	Login    adminservice.LoginProtection
	Platform *platform.Platform
	DevMode  bool `wire:"debug"`
}

// AdminModule 是 admin 模块的装配结果：Service 供其他模块共享，Tasks 交启动层。
type AdminModule struct {
	Service *adminservice.Service

	platform *platform.Platform
	devMode  bool
	tasks    []lifecycle.BackgroundTask
}

// NewAdminModule 构造 admin 服务；本模块 Model 全部由 adminservice.NewService 组合。
func NewAdminModule(d AdminDeps) *AdminModule {
	svc := adminservice.NewService(d.Platform.DB, adminservice.WithLoginProtection(d.Login))
	return &AdminModule{
		Service:  svc,
		platform: d.Platform,
		devMode:  d.DevMode,
		tasks:    admintasks.Tasks(svc),
	}
}

// Setup 挂载 admin 的 API、后台页面、数据权限和调试登录。
func (m *AdminModule) Setup() {
	if m == nil || m.platform == nil {
		return
	}
	p := m.platform
	m.Service.BootstrapDataRules(m.platform.DB)
	SetupRoutes(p, m.Service, m.devMode)
}

// Tasks 交出 admin 的后台循环，启动与停止仍由应用启动层负责。
func (m *AdminModule) Tasks() []lifecycle.BackgroundTask {
	return m.tasks
}
