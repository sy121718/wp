package adminhttp

import (
	adminenums "go_wp/internal/module/admin/enums"
	"net/http"
	"strconv"
	"time"

	"go_wp/internal/middleware/builtin"
	admincontract "go_wp/internal/module/admin/contract"
	admintasks "go_wp/internal/module/admin/inbound/tasks"
	adminservice "go_wp/internal/module/admin/service"
	"go_wp/pkg/lifecycle"
	mw "go_wp/pkg/middleware"
	"go_wp/pkg/platform"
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
	admin     admincontract.AdminService
	role      admincontract.RoleService
	menu      admincontract.MenuService
	rule      admincontract.RuleService
	audit     auditReader
	homePrefs admincontract.HomePrefPort
}

func NewHandle(svc *adminservice.Service) *Handle {
	return &Handle{
		admin:     svc,
		role:      svc,
		menu:      svc,
		rule:      svc,
		audit:     svc,
		homePrefs: svc,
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
		authorized.GET("/list", h.AdminList)
		authorized.GET("/detail", h.AdminDetail)
		authorized.POST("/create", h.AdminCreate)
		authorized.POST("/edit", h.AdminEdit)
		authorized.POST("/delete", h.AdminDelete)
		authorized.GET("/role/list", h.AdminRoleList)
		authorized.SuccessFragment().Scene("admin.write").POST("/role/save", h.AdminRoleSave)
		authorized.GET("/menu/list", h.AdminMenuList)
		authorized.SuccessFragment().Scene("admin.write").POST("/menu/save", h.AdminMenuSave)
	}

	role := p.BaseAPI.Group("/role").JSON().Scene(adminErrScene).WithMeta(mw.RouteAuthzMetaKey, mw.AuthzTarget{})
	role.Use(
		mw.SessionAuthMiddleware(),
		builtin.CSRFMiddleware(),
		mw.CasbinMiddleware(),
		AuditMiddleware(svc),
	)
	{
		role.GET("/list", h.RoleList)
		role.GET("/detail", h.RoleDetail)
		role.POST("/create", h.RoleCreate).OnSuccess(adminenums.MsgSuccess)
		role.POST("/update", h.RoleUpdate).OnSuccess(adminenums.MsgSuccess)
		role.POST("/delete", h.RoleDelete).OnSuccess(adminenums.MsgSuccess)
		role.GET("/menu/list", h.RoleMenuList)
		role.SuccessFragment().Scene("admin.write").POST("/menu/save", h.RoleMenuSave)
		role.GET("/user/list", h.RoleUserList)
		role.POST("/user/save", h.RoleUserSave).OnSuccess(adminenums.MsgSuccess)
	}

	menu := p.BaseAPI.Group("/menu").JSON().Scene(adminErrScene).WithMeta(mw.RouteAuthzMetaKey, mw.AuthzTarget{})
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

	datarule := p.BaseAPI.Group("/datarule").JSON().Scene(adminErrScene).WithMeta(mw.RouteAuthzMetaKey, mw.AuthzTarget{})
	datarule.Use(
		mw.SessionAuthMiddleware(),
		builtin.CSRFMiddleware(),
		mw.CasbinMiddleware(),
		AuditMiddleware(svc),
	)
	{
		datarule.GET("/list", h.RuleList)
		datarule.GET("/detail", h.RuleDetail)
		datarule.POST("/create", h.RuleCreate).OnSuccess(adminenums.MsgSuccess)
		datarule.POST("/update", h.RuleUpdate).OnSuccess(adminenums.MsgSuccess)
		datarule.POST("/delete", h.RuleDelete).OnSuccess(adminenums.MsgSuccess)
		datarule.GET("/schema/list", h.RuleSchemaList)
		datarule.GET("/schema/detail", h.RuleSchemaDetail)
		datarule.GET("/assignment/list", h.RuleAssignmentList)
		datarule.POST("/assignment/save", h.RuleAssignmentSave).OnSuccess(adminenums.MsgSuccess)
	}

	setupAdminPages(p.AdminPages, h)
	p.Router.Page().Scene(adminErrScene).GET("/admin/login", AdminLoginPage)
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

	adminPages.GET("/administrators",
		mw.PageAuthz("/api/admin/list"),
		builtin.DataRuleContextMiddleware(), h.AdministratorsPage).Name("admin.system.administrators")

	adminPages.GET("/administrators/new",
		mw.PageAuthzAs("/api/admin/create", "POST"),
		builtin.DataRuleContextMiddleware(), h.AdministratorsNewDrawer).Fragment().Name("admin.system.administratorsNew")

	adminPages.GET("/administrators/edit",
		mw.PageAuthzAs("/api/admin/edit", "POST"),
		builtin.DataRuleContextMiddleware(), h.AdministratorsEditDrawer).Fragment().Name("admin.system.administratorsEdit")

	adminPages.POST("/administrators/create", mw.CasbinMiddlewareForPath("/api/admin/create"), builtin.DataRuleContextMiddleware(), h.AdministratorsCreate).Name("admin.system.administratorsCreate")

	adminPages.POST("/administrators/update", mw.CasbinMiddlewareForPath("/api/admin/edit"), builtin.DataRuleContextMiddleware(), h.AdministratorsUpdate).Name("admin.system.administratorsUpdate")

	adminPages.POST("/administrators/delete", mw.CasbinMiddlewareForPath("/api/admin/delete"), builtin.DataRuleContextMiddleware(), h.AdministratorsDelete).Name("admin.system.administratorsDelete")

	adminPages.POST("/administrators/bulk-delete", mw.CasbinMiddlewareForPath("/api/admin/delete"), builtin.DataRuleContextMiddleware(), h.AdministratorsBulkDelete).Name("admin.system.administratorsBulkDelete")

	privatePages := adminPages.Group("", web.NoStore)
	privatePages.Fragment().Scene("admin.drawer").GET("/administrators/roles/drawer", mw.CasbinMiddlewareForPath("/api/admin/role/list"),
		builtin.DataRuleContextMiddleware(), h.AdministratorRolesDrawer).Name("admin.system.administratorsRolesDrawer")

	privatePages.Fragment().Scene("admin.drawer").GET("/administrators/menus/drawer", mw.CasbinMiddlewareForPath("/api/admin/menu/list"),
		builtin.DataRuleContextMiddleware(), h.AdministratorMenusDrawer).Name("admin.system.administratorsMenusDrawer")

	adminPages.GET("/roles",
		mw.PageAuthz("/api/role/list"),
		h.RolesPage).Name("admin.system.roles")

	adminPages.GET("/roles/new",
		mw.PageAuthzAs("/api/role/create", "POST"),
		h.RolesNewDrawer).Fragment().Name("admin.system.rolesNew")

	adminPages.Scene("admin.roleEdit").GET("/roles/edit",
		mw.PageAuthzAs("/api/role/update", "POST"),
		h.RolesEditDrawer).Fragment().Name("admin.system.rolesEdit")

	adminPages.POST("/roles/create", mw.CasbinMiddlewareForPath("/api/role/create"), h.RolesCreate).Name("admin.system.rolesCreate")

	adminPages.POST("/roles/update", mw.CasbinMiddlewareForPath("/api/role/update"), h.RolesUpdate).Name("admin.system.rolesUpdate")

	adminPages.POST("/roles/delete", mw.CasbinMiddlewareForPath("/api/role/delete"), h.RolesDelete).Name("admin.system.rolesDelete")

	adminPages.POST("/roles/bulk-delete", mw.CasbinMiddlewareForPath("/api/role/delete"), h.RolesBulkDelete).Name("admin.system.rolesBulkDelete")

	privatePages.Fragment().Scene("admin.rolePermissions").GET("/roles/permissions/drawer", mw.CasbinMiddlewareForPath("/api/role/menu/list"),
		h.RolePermissionsDrawer).Name("admin.system.rolesPermissionsDrawer")

	mw.GuardPage(privatePages.GET("/menus", h.MenusPage).Page().Name("admin.system.menus"), "/api/menu/tree")
	mw.GuardPageAs(privatePages.GET("/menus/new", h.MenusNewDrawer).Fragment().Name("admin.system.menusNew"), "/api/menu/create", http.MethodPost)
	mw.GuardPageAs(privatePages.GET("/menus/edit", h.MenusEditDrawer).Fragment().Name("admin.system.menusEdit"), "/api/menu/update", http.MethodPost)
	forms := adminPages.Group("")
	mw.GuardFragment(forms.POST("/menus/create", h.MenusCreate).Name("admin.system.menusCreate"), "/api/menu/create")
	mw.GuardFragment(forms.POST("/menus/update", h.MenusUpdate).Name("admin.system.menusUpdate"), "/api/menu/update")
	mw.GuardFragment(forms.POST("/menus/delete", h.MenusDelete).Name("admin.system.menusDelete"), "/api/menu/delete")
	mw.GuardFragment(forms.POST("/menus/bulk-delete", h.MenusDelete).Name("admin.system.menusBulkDelete"), "/api/menu/delete")

	adminPages.GET("/datarules",
		mw.PageAuthz("/api/datarule/list"),
		h.DatarulesPage).Name("admin.system.datarules")

	adminPages.Scene("admin.datarule").GET("/datarules/new",
		mw.PageAuthzAs("/api/datarule/create", "POST"),
		h.DatarulesNewDrawer).Fragment().Name("admin.system.datarulesNew")

	adminPages.Scene("admin.datarule").GET("/datarules/edit",
		mw.PageAuthzAs("/api/datarule/update", "POST"),
		h.DatarulesEditDrawer).Fragment().Name("admin.system.datarulesEdit")

	adminPages.POST("/datarules/create", mw.CasbinMiddlewareForPath("/api/datarule/create"), h.DatarulesCreate).Name("admin.system.datarulesCreate")

	adminPages.POST("/datarules/update", mw.CasbinMiddlewareForPath("/api/datarule/update"), h.DatarulesUpdate).Name("admin.system.datarulesUpdate")

	adminPages.POST("/datarules/delete", mw.CasbinMiddlewareForPath("/api/datarule/delete"), h.DatarulesDelete).Name("admin.system.datarulesDelete")

	adminPages.POST("/datarules/bulk-delete", mw.CasbinMiddlewareForPath("/api/datarule/delete"), h.DatarulesBulkDelete).Name("admin.system.datarulesBulkDelete")

	// 语言切换只改当前登录管理员自己的语言 cookie 并回到原页，不读任何业务数据，
	// 已由 adminPages 组校验后台登录态，不绑定管理员列表权限，避免普通角色 403。
	adminPages.GET("/lang", AdminLangSwitch).Name("admin.system.lang")

	// 统一操作与审计日志页（管理 → 操作日志）
	adminPages.GET("/system/audit-logs", mw.PageAuthz("/admin/system/audit-logs"), h.AuditLogsPage).Name("admin.system.auditLogs")
	adminPages.Scene("audit_export").Stream().GET("/system/audit-logs/export", web.NoStore, mw.CasbinMiddlewareForPathAs("/admin/system/audit-logs", http.MethodGet), h.AuditLogsExport).Name("admin.system.auditLogsExport")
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
	m.Service.BootstrapDataRules(m.platform.DB)
	SetupRoutes(p, m.Service, m.devMode)
}

// Tasks 交出 admin 的后台循环，启动与停止仍由应用启动层负责。
func (m *AdminModule) Tasks() []lifecycle.BackgroundTask {
	return m.tasks
}

// checkBulkDeleteOverLimit 在绑定之后、调用业务之前拦下超限的批量删除。
//
// 上限是**请求形状**而不是业务规则：超限整批拒绝、只回一句受控提示，
// 不返回逐条明细。service 侧的 checkBulkDeleteLimit 是同一判据的第二道。
func checkBulkDeleteOverLimit(ids []uint64) error {
	raw := make([]string, 0, len(ids))
	for _, id := range ids {
		raw = append(raw, strconv.FormatUint(id, 10))
	}
	_, err := bulkids.Normalize(raw)
	return err
}
