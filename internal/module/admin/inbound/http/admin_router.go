package adminhttp

import (
	"net/http"
	"strconv"
	"time"

	"go_wp/internal/middleware/builtin"
	admincontract "go_wp/internal/module/admin/contract"
	admintasks "go_wp/internal/module/admin/inbound/tasks"
	admindatarules "go_wp/internal/module/admin/outbound/datarules"
	adminservice "go_wp/internal/module/admin/service"
	"go_wp/pkg/lifecycle"
	mw "go_wp/pkg/middleware"
	"go_wp/pkg/platform"
	"go_wp/pkg/view"
	"go_wp/pkg/web"
	"go_wp/pkg/web/bulkids"
)

const (
	loginRateLimit  = 10
	loginRateWindow = time.Minute

	adminErrScene = "admin"

	// 系统实体表单共用一份成功结论；Next 决定回哪个列表。
)

// Handle 是 admin 各业务域的控制器集合：页面与写端点共享同一批服务契约。
type Handle struct {
	admin admincontract.AdminService
	role  admincontract.RoleService
	perm  admincontract.PermService
	menu  admincontract.MenuService
	rule  admincontract.RuleService
	audit auditReader
}

func NewHandle(svc *adminservice.Service) *Handle {
	return &Handle{
		admin: svc,
		role:  svc,
		perm:  svc,
		menu:  svc,
		rule:  svc,
		audit: svc,
	}
}

func NewHandleWithDeps(
	admin admincontract.AdminService,
	role admincontract.RoleService,
	perm admincontract.PermService,
	menu admincontract.MenuService,
	rule admincontract.RuleService,
) *Handle {
	return &Handle{admin: admin, role: role, perm: perm, menu: menu, rule: rule}
}

// SetupRoutes 是 admin 模块唯一的装配入口：API、后台页面、登录页与调试入口都从这里挂。
// 权限码不在代码里声明，由数据库数据决定。
func SetupRoutes(p *platform.Platform, svc *adminservice.Service, devMode bool) {
	if p == nil || svc == nil {
		return
	}
	h := NewHandle(svc)
	g := p.NewRouteGroup()

	admin := g.Group("/admin")

	admin.POST("/login",
		AuditMiddleware(svc),
		mw.RequestRateLimitMiddleware(loginRateLimit, loginRateWindow),
		h.AdminLogin)

	auth := admin.Group("")
	auth.Use(
		mw.SessionAuthMiddleware(),
		builtin.CSRFMiddleware(),
		builtin.DataRuleContextMiddleware(),
		AuditMiddleware(svc),
	)
	{
		auth.POST("/logout", h.AdminLogout)
		auth.GET("/profile", h.AdminProfile)
	}

	authorized := admin.Group("")
	authorized.Use(
		mw.SessionAuthMiddleware(),
		builtin.CSRFMiddleware(),
		mw.CasbinMiddleware(),
		builtin.DataRuleContextMiddleware(),
		AuditMiddleware(svc),
	)
	{
		authorized.GET("/list", h.AdminList)
		authorized.GET("/detail", h.AdminDetail)
		authorized.POST("/create", h.AdminCreate)
		authorized.POST("/edit", h.AdminEdit)
		authorized.POST("/delete", h.AdminDelete)
		authorized.GET("/role/list", h.AdminRoleList)
		authorized.Group("").Fragment().POST("/role/save", h.AdminRoleSave)
		authorized.GET("/menu/list", h.AdminMenuList)
		authorized.Group("").Fragment().POST("/menu/save", h.AdminMenuSave)
	}

	role := g.Group("/role")
	role.Use(
		mw.SessionAuthMiddleware(),
		builtin.CSRFMiddleware(),
		mw.CasbinMiddleware(),
		AuditMiddleware(svc),
	)
	{
		role.GET("/list", h.RoleList)
		role.GET("/detail", h.RoleDetail)
		role.POST("/create", h.RoleCreate)
		role.POST("/update", h.RoleUpdate)
		role.POST("/delete", h.RoleDelete)
		role.GET("/menu/list", h.RoleMenuList)
		role.Group("").Fragment().POST("/menu/save", h.RoleMenuSave)
		role.GET("/user/list", h.RoleUserList)
		role.POST("/user/save", h.RoleUserSave)
	}

	perm := g.Group("/permission")
	perm.Use(
		mw.SessionAuthMiddleware(),
		builtin.CSRFMiddleware(),
		mw.CasbinMiddleware(),
		AuditMiddleware(svc),
	)
	{
		perm.GET("/list", h.PermList)
		perm.GET("/detail", h.PermDetail)
		perm.GET("/options", h.PermOptions)
		perm.POST("/create", h.PermCreate)
		perm.POST("/update", h.PermUpdate)
		perm.POST("/delete", h.PermDelete)
	}

	menu := g.Group("/menu")
	menu.Use(
		mw.SessionAuthMiddleware(),
		builtin.CSRFMiddleware(),
		mw.CasbinMiddleware(),
		AuditMiddleware(svc),
	)
	{
		menu.GET("/tree", h.MenuTree)
		menu.GET("/detail", h.MenuDetail)
		menu.POST("/create", h.MenuCreate)
		menu.POST("/update", h.MenuUpdate)
		menu.POST("/delete", h.MenuDelete)
	}

	datarule := g.Group("/datarule")
	datarule.Use(
		mw.SessionAuthMiddleware(),
		builtin.CSRFMiddleware(),
		mw.CasbinMiddleware(),
		AuditMiddleware(svc),
	)
	{
		datarule.GET("/list", h.RuleList)
		datarule.GET("/detail", h.RuleDetail)
		datarule.POST("/create", h.RuleCreate)
		datarule.POST("/update", h.RuleUpdate)
		datarule.POST("/delete", h.RuleDelete)
		datarule.GET("/schema/list", h.RuleSchemaList)
		datarule.GET("/schema/detail", h.RuleSchemaDetail)
		datarule.GET("/assignment/list", h.RuleAssignmentList)
		datarule.POST("/assignment/save", h.RuleAssignmentSave)
	}

	setupAdminPages(p.AdminPages, h)
	p.Router.Group("").Page().GET("/admin/login", AdminLoginPage)
	if AdminDevLoginEnabled() {
		p.Router.GET("/admin/dev-login", h.DevLogin)
	}
}

// setupAdminPages 挂载后台页面与页面写端点；它只由 SetupRoutes 调用。
func setupAdminPages(adminPages *web.Router, h *Handle) {
	if adminPages == nil || h == nil {
		return
	}

	adminPages.GET("/my/profile", mw.PageAuthz("/admin/my/profile"), h.MyProfilePage).Name("admin.system.myProfile")
	adminPages.Group("").Fragment().POST("/my/profile/update", mw.CasbinMiddlewareForPath("/admin/my/profile/update"), h.MyProfileUpdate).Name("admin.system.myProfileUpdate")

	adminPages.GET("/my/password", mw.PageAuthz("/admin/my/password"), h.MyPasswordPage).Name("admin.system.myPassword")
	adminPages.Group("").Fragment().POST("/my/password/update", mw.CasbinMiddlewareForPath("/admin/my/password/update"), h.MyPasswordUpdate).Name("admin.system.myPasswordUpdate")

	// 登出只认会话与 CSRF，不挂后台权限：任何已登录管理员都能退出。
	adminPages.Group("").Fragment().POST("/logout", h.AdminLogoutFragment).Name("admin.system.logout")

	adminPages.GET("/administrators",
		mw.PageAuthz("/api/admin/list"),
		h.AdministratorsPage).Name("admin.system.administrators")

	adminPages.Group("").Fragment().GET("/administrators/new",
		mw.PageAuthzAs("/api/admin/create", "POST"),
		h.AdministratorsNewDrawer).Name("admin.system.administratorsNew")

	adminPages.Group("").Fragment().GET("/administrators/edit",
		mw.PageAuthzAs("/api/admin/edit", "POST"),
		h.AdministratorsEditDrawer).Name("admin.system.administratorsEdit")

	adminPages.Group("").Fragment().POST("/administrators/create", mw.CasbinMiddlewareForPath("/api/admin/create"), h.AdministratorsCreate).Name("admin.system.administratorsCreate")

	adminPages.Group("").Fragment().POST("/administrators/update", mw.CasbinMiddlewareForPath("/api/admin/edit"), h.AdministratorsUpdate).Name("admin.system.administratorsUpdate")

	adminPages.Group("").Fragment().POST("/administrators/delete", mw.CasbinMiddlewareForPath("/api/admin/delete"), h.AdministratorsDelete).Name("admin.system.administratorsDelete")

	adminPages.Group("").Fragment().POST("/administrators/bulk-delete", mw.CasbinMiddlewareForPath("/api/admin/delete"), h.AdministratorsBulkDelete).Name("admin.system.administratorsBulkDelete")

	adminPages.Group("").Fragment().GET("/administrators/roles/drawer", mw.CasbinMiddlewareForPath("/api/admin/role/list"),
		h.AdministratorRolesDrawer).Name("admin.system.administratorsRolesDrawer")

	adminPages.Group("").Fragment().GET("/administrators/menus/drawer", mw.CasbinMiddlewareForPath("/api/admin/menu/list"),
		h.AdministratorMenusDrawer).Name("admin.system.administratorsMenusDrawer")

	adminPages.GET("/roles",
		mw.PageAuthz("/api/role/list"),
		h.RolesPage).Name("admin.system.roles")

	adminPages.Group("").Fragment().GET("/roles/new",
		mw.PageAuthzAs("/api/role/create", "POST"),
		h.RolesNewDrawer).Name("admin.system.rolesNew")

	adminPages.Group("").Fragment().GET("/roles/edit",
		mw.PageAuthzAs("/api/role/update", "POST"),
		h.RolesEditDrawer).Name("admin.system.rolesEdit")

	adminPages.Group("").Fragment().POST("/roles/create", mw.CasbinMiddlewareForPath("/api/role/create"), h.RolesCreate).Name("admin.system.rolesCreate")

	adminPages.Group("").Fragment().POST("/roles/update", mw.CasbinMiddlewareForPath("/api/role/update"), h.RolesUpdate).Name("admin.system.rolesUpdate")

	adminPages.Group("").Fragment().POST("/roles/delete", mw.CasbinMiddlewareForPath("/api/role/delete"), h.RolesDelete).Name("admin.system.rolesDelete")

	adminPages.Group("").Fragment().POST("/roles/bulk-delete", mw.CasbinMiddlewareForPath("/api/role/delete"), h.RolesBulkDelete).Name("admin.system.rolesBulkDelete")

	adminPages.Group("").Fragment().GET("/roles/permissions/drawer", mw.CasbinMiddlewareForPath("/api/role/menu/list"),
		h.RolePermissionsDrawer).Name("admin.system.rolesPermissionsDrawer")

	adminPages.GET("/menus",
		mw.PageAuthz("/api/menu/tree"),
		h.MenusPage).Name("admin.system.menus")

	adminPages.Group("").Fragment().GET("/menus/new",
		mw.PageAuthzAs("/api/menu/create", "POST"),
		h.MenusNewDrawer).Name("admin.system.menusNew")

	adminPages.Group("").Fragment().GET("/menus/edit",
		mw.PageAuthzAs("/api/menu/update", "POST"),
		h.MenusEditDrawer).Name("admin.system.menusEdit")

	adminPages.Group("").Fragment().POST("/menus/create", mw.CasbinMiddlewareForPath("/api/menu/create"), h.MenusCreate).Name("admin.system.menusCreate")

	adminPages.Group("").Fragment().POST("/menus/update", mw.CasbinMiddlewareForPath("/api/menu/update"), h.MenusUpdate).Name("admin.system.menusUpdate")

	adminPages.Group("").Fragment().POST("/menus/delete", mw.CasbinMiddlewareForPath("/api/menu/delete"), h.MenusDelete).Name("admin.system.menusDelete")

	adminPages.Group("").Fragment().POST("/menus/bulk-delete", mw.CasbinMiddlewareForPath("/api/menu/delete"), h.MenusBulkDelete).Name("admin.system.menusBulkDelete")

	adminPages.GET("/permissions", mw.PageAuthz("/api/permission/list"),
		h.PermissionsPage).Name("admin.system.permissions")

	adminPages.Group("").Fragment().GET("/permissions/new",
		mw.PageAuthzAs("/api/permission/create", "POST"),
		h.PermissionsNewDrawer).Name("admin.system.permissionsNew")

	adminPages.Group("").Fragment().GET("/permissions/edit",
		mw.PageAuthzAs("/api/permission/update", "POST"),
		h.PermissionsEditDrawer).Name("admin.system.permissionsEdit")

	adminPages.Group("").Fragment().POST("/permissions/create", mw.CasbinMiddlewareForPath("/api/permission/create"), h.PermissionsCreate).Name("admin.system.permissionsCreate")

	adminPages.Group("").Fragment().POST("/permissions/update", mw.CasbinMiddlewareForPath("/api/permission/update"), h.PermissionsUpdate).Name("admin.system.permissionsUpdate")

	adminPages.Group("").Fragment().POST("/permissions/delete", mw.CasbinMiddlewareForPath("/api/permission/delete"), h.PermissionsDelete).Name("admin.system.permissionsDelete")

	adminPages.Group("").Fragment().POST("/permissions/bulk-delete", mw.CasbinMiddlewareForPath("/api/permission/delete"), h.PermissionsBulkDelete).Name("admin.system.permissionsBulkDelete")

	adminPages.GET("/datarules",
		mw.PageAuthz("/api/datarule/list"),
		h.DatarulesPage).Name("admin.system.datarules")

	adminPages.Group("").Fragment().GET("/datarules/new",
		mw.PageAuthzAs("/api/datarule/create", "POST"),
		h.DatarulesNewDrawer).Name("admin.system.datarulesNew")

	adminPages.Group("").Fragment().GET("/datarules/edit",
		mw.PageAuthzAs("/api/datarule/update", "POST"),
		h.DatarulesEditDrawer).Name("admin.system.datarulesEdit")

	adminPages.Group("").Fragment().POST("/datarules/create", mw.CasbinMiddlewareForPath("/api/datarule/create"), h.DatarulesCreate).Name("admin.system.datarulesCreate")

	adminPages.Group("").Fragment().POST("/datarules/update", mw.CasbinMiddlewareForPath("/api/datarule/update"), h.DatarulesUpdate).Name("admin.system.datarulesUpdate")

	adminPages.Group("").Fragment().POST("/datarules/delete", mw.CasbinMiddlewareForPath("/api/datarule/delete"), h.DatarulesDelete).Name("admin.system.datarulesDelete")

	adminPages.Group("").Fragment().POST("/datarules/bulk-delete", mw.CasbinMiddlewareForPath("/api/datarule/delete"), h.DatarulesBulkDelete).Name("admin.system.datarulesBulkDelete")

	// 语言切换只改当前登录管理员自己的语言 cookie 并回到原页，不读任何业务数据，
	// 已由 adminPages 组校验后台登录态，不绑定管理员列表权限，避免普通角色 403。
	adminPages.GET("/lang", AdminLangSwitch).Name("admin.system.lang")

	// 统一操作与审计日志页（管理 → 操作日志）
	adminPages.GET("/system/audit-logs", mw.PageAuthz("/admin/system/audit-logs"), h.AuditLogsPage).Name("admin.system.auditLogs")
	adminPages.GET("/system/audit-logs/export", mw.CasbinMiddlewareForPathAs("/admin/system/audit-logs", http.MethodGet), h.AuditLogsExport).Name("admin.system.auditLogsExport")
}

// AdminDeps 是 admin 模块构造与挂载所需的依赖。
type AdminDeps struct {
	Platform *platform.Platform
	DevMode  bool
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
	svc := adminservice.NewService(d.Platform.DB)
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
	admindatarules.Bootstrap(m.Service, m.platform.DB)
	SetupRoutes(p, m.Service, m.devMode)
}

// Tasks 交出 admin 的后台循环，启动与停止仍由应用启动层负责。
func (m *AdminModule) Tasks() []lifecycle.BackgroundTask {
	return m.tasks
}

// rejectBulkDeleteOverLimit 在绑定之后、调用业务之前拦下超限的批量删除。
//
// 上限是**请求形状**而不是业务规则：超限整批拒绝、只回一句受控提示，
// 不返回逐条明细。service 侧的 checkBulkDeleteLimit 是同一判据的第二道。
func rejectBulkDeleteOverLimit(c *web.Ctx, ids []uint64) bool {
	raw := make([]string, 0, len(ids))
	for _, id := range ids {
		raw = append(raw, strconv.FormatUint(id, 10))
	}
	if _, err := bulkids.Normalize(raw); err != nil {
		view.FailScene(c, adminErrScene, err)
		return true
	}
	return false
}
