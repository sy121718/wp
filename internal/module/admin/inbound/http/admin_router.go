package adminhttp

import (
	"strconv"
	"time"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	"go_wp/internal/appcore"
	"go_wp/internal/middleware/builtin"
	admincontract "go_wp/internal/module/admin/contract"
	adminenums "go_wp/internal/module/admin/enums"
	admintasks "go_wp/internal/module/admin/inbound/tasks"
	adminservice "go_wp/internal/module/admin/service"
	"go_wp/pkg/binding"
	"go_wp/pkg/bulkids"
	"go_wp/pkg/lifecycle"
	mw "go_wp/pkg/middleware"
	"go_wp/pkg/platform"
	"go_wp/pkg/view"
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
}

func NewHandle(svc *adminservice.Service) *Handle {
	return &Handle{
		admin: svc,
		role:  svc,
		perm:  svc,
		menu:  svc,
		rule:  svc,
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
		builtin.RequestRateLimitMiddleware(loginRateLimit, loginRateWindow),
		h.AdminLogin)

	auth := admin.Group("").Use(
		builtin.SessionAuthMiddleware(),
		builtin.CSRFMiddleware(),
		builtin.DataRuleContextMiddleware(),
	)
	{
		auth.POST("/logout", h.AdminLogout)
		auth.GET("/profile", h.AdminProfile)
	}

	authorized := admin.Group("").Use(
		builtin.SessionAuthMiddleware(),
		builtin.CSRFMiddleware(),
		builtin.CasbinMiddleware(),
		builtin.DataRuleContextMiddleware(),
	)
	{
		authorized.GET("/list", h.AdminList)
		authorized.GET("/detail", h.AdminDetail)
		authorized.POST("/create", h.AdminCreate)
		authorized.POST("/edit", h.AdminEdit)
		authorized.POST("/delete", h.AdminDelete)
		authorized.GET("/role/list", h.AdminRoleList)
		authorized.POST("/role/save", view.HTMLFragment, h.AdminRoleSave)
		authorized.GET("/menu/list", h.AdminMenuList)
		authorized.POST("/menu/save", view.HTMLFragment, h.AdminMenuSave)
	}

	role := g.Group("/role").Use(
		builtin.SessionAuthMiddleware(),
		builtin.CSRFMiddleware(),
		builtin.CasbinMiddleware(),
	)
	{
		role.GET("/list", h.RoleList)
		role.GET("/detail", h.RoleDetail)
		role.POST("/create", h.RoleCreate)
		role.POST("/update", h.RoleUpdate)
		role.POST("/delete", h.RoleDelete)
		role.GET("/menu/list", h.RoleMenuList)
		role.POST("/menu/save", view.HTMLFragment, h.RoleMenuSave)
		role.GET("/user/list", h.RoleUserList)
		role.POST("/user/save", h.RoleUserSave)
	}

	perm := g.Group("/permission").Use(
		builtin.SessionAuthMiddleware(),
		builtin.CSRFMiddleware(),
		builtin.CasbinMiddleware(),
	)
	{
		perm.GET("/list", h.PermList)
		perm.GET("/detail", h.PermDetail)
		perm.GET("/options", h.PermOptions)
		perm.POST("/create", h.PermCreate)
		perm.POST("/update", h.PermUpdate)
		perm.POST("/delete", h.PermDelete)
	}

	menu := g.Group("/menu").Use(
		builtin.SessionAuthMiddleware(),
		builtin.CSRFMiddleware(),
		builtin.CasbinMiddleware(),
	)
	{
		menu.GET("/tree", h.MenuTree)
		menu.GET("/detail", h.MenuDetail)
		menu.POST("/create", h.MenuCreate)
		menu.POST("/update", h.MenuUpdate)
		menu.POST("/delete", h.MenuDelete)
	}

	datarule := g.Group("/datarule").Use(
		builtin.SessionAuthMiddleware(),
		builtin.CSRFMiddleware(),
		builtin.CasbinMiddleware(),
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
	p.Router.GET("/admin/login", view.HTMLPage, AdminLoginPage)
	if devMode {
		p.Router.GET("/admin/dev-login", h.DevLogin)
	}
}

// setupAdminPages 挂载后台页面与页面写端点；它只由 SetupRoutes 调用。
func setupAdminPages(adminPages *gin.RouterGroup, h *Handle) {
	if adminPages == nil || h == nil {
		return
	}

	adminPages.GET("/my/profile", mw.PageAuthz("/admin/my/profile"), h.MyProfilePage)
	adminPages.POST("/my/profile/update", view.HTMLFragment, builtin.CasbinMiddlewareForPath("/admin/my/profile/update"), h.MyProfileUpdate)

	adminPages.GET("/my/password", mw.PageAuthz("/admin/my/password"), h.MyPasswordPage)
	adminPages.POST("/my/password/update", view.HTMLFragment, builtin.CasbinMiddlewareForPath("/admin/my/password/update"), h.MyPasswordUpdate)

	// 登出只认会话与 CSRF，不挂后台权限：任何已登录管理员都能退出。
	adminPages.POST("/logout", view.HTMLFragment, h.AdminLogoutFragment)

	adminPages.GET("/administrators",
		mw.PageAuthz("/api/admin/list"),
		h.AdministratorsPage)

	adminPages.GET("/administrators/new",
		mw.PageAuthzAs("/api/admin/create", "POST"),
		h.AdministratorsNewPage)

	adminPages.GET("/administrators/edit",
		mw.PageAuthzAs("/api/admin/edit", "POST"),
		h.AdministratorsEditPage)

	adminPages.POST("/administrators/create", view.HTMLFragment, builtin.CasbinMiddlewareForPath("/api/admin/create"), h.AdministratorsCreate)

	adminPages.POST("/administrators/update", view.HTMLFragment, builtin.CasbinMiddlewareForPath("/api/admin/edit"), h.AdministratorsUpdate)

	adminPages.POST("/administrators/delete", view.HTMLFragment, builtin.CasbinMiddlewareForPath("/api/admin/delete"), h.AdministratorsDelete)

	adminPages.POST("/administrators/bulk-delete", view.HTMLFragment, builtin.CasbinMiddlewareForPath("/api/admin/delete"), h.AdministratorsBulkDelete)

	adminPages.GET("/administrators/roles/drawer", view.HTMLFragment, builtin.CasbinMiddlewareForPath("/api/admin/role/list"),
		h.AdministratorRolesDrawer)

	adminPages.GET("/administrators/menus/drawer", view.HTMLFragment, builtin.CasbinMiddlewareForPath("/api/admin/menu/list"),
		h.AdministratorMenusDrawer)

	adminPages.GET("/roles",
		mw.PageAuthz("/api/role/list"),
		h.RolesPage)

	adminPages.GET("/roles/new",
		mw.PageAuthzAs("/api/role/create", "POST"),
		h.RolesNewPage)

	adminPages.GET("/roles/edit",
		mw.PageAuthzAs("/api/role/update", "POST"),
		h.RolesEditPage)

	adminPages.POST("/roles/create", view.HTMLFragment, builtin.CasbinMiddlewareForPath("/api/role/create"), h.RolesCreate)

	adminPages.POST("/roles/update", view.HTMLFragment, builtin.CasbinMiddlewareForPath("/api/role/update"), h.RolesUpdate)

	adminPages.POST("/roles/delete", view.HTMLFragment, builtin.CasbinMiddlewareForPath("/api/role/delete"), h.RolesDelete)

	adminPages.POST("/roles/bulk-delete", view.HTMLFragment, builtin.CasbinMiddlewareForPath("/api/role/delete"), h.RolesBulkDelete)

	adminPages.GET("/roles/permissions/drawer", view.HTMLFragment, builtin.CasbinMiddlewareForPath("/api/role/menu/list"),
		h.RolePermissionsDrawer)

	adminPages.GET("/menus",
		mw.PageAuthz("/api/menu/tree"),
		h.MenusPage)

	adminPages.GET("/menus/new",
		mw.PageAuthzAs("/api/menu/create", "POST"),
		h.MenusNewPage)

	adminPages.GET("/menus/edit",
		mw.PageAuthzAs("/api/menu/update", "POST"),
		h.MenusEditPage)

	adminPages.POST("/menus/create", view.HTMLFragment, builtin.CasbinMiddlewareForPath("/api/menu/create"), h.MenusCreate)

	adminPages.POST("/menus/update", view.HTMLFragment, builtin.CasbinMiddlewareForPath("/api/menu/update"), h.MenusUpdate)

	adminPages.POST("/menus/delete", view.HTMLFragment, builtin.CasbinMiddlewareForPath("/api/menu/delete"), h.MenusDelete)

	adminPages.POST("/menus/bulk-delete", view.HTMLFragment, builtin.CasbinMiddlewareForPath("/api/menu/delete"), h.MenusBulkDelete)

	adminPages.GET("/permissions", mw.PageAuthz("/api/permission/list"),
		h.PermissionsPage)

	adminPages.GET("/permissions/new",
		mw.PageAuthzAs("/api/permission/create", "POST"),
		h.PermissionsNewPage)

	adminPages.GET("/permissions/edit",
		mw.PageAuthzAs("/api/permission/update", "POST"),
		h.PermissionsEditPage)

	adminPages.POST("/permissions/create", view.HTMLFragment, builtin.CasbinMiddlewareForPath("/api/permission/create"), h.PermissionsCreate)

	adminPages.POST("/permissions/update", view.HTMLFragment, builtin.CasbinMiddlewareForPath("/api/permission/update"), h.PermissionsUpdate)

	adminPages.POST("/permissions/delete", view.HTMLFragment, builtin.CasbinMiddlewareForPath("/api/permission/delete"), h.PermissionsDelete)

	adminPages.POST("/permissions/bulk-delete", view.HTMLFragment, builtin.CasbinMiddlewareForPath("/api/permission/delete"), h.PermissionsBulkDelete)

	adminPages.GET("/datarules",
		mw.PageAuthz("/api/datarule/list"),
		h.DatarulesPage)

	adminPages.GET("/datarules/new",
		mw.PageAuthzAs("/api/datarule/create", "POST"),
		h.DatarulesNewPage)

	adminPages.GET("/datarules/edit",
		mw.PageAuthzAs("/api/datarule/update", "POST"),
		h.DatarulesEditPage)

	adminPages.POST("/datarules/create", view.HTMLFragment, builtin.CasbinMiddlewareForPath("/api/datarule/create"), h.DatarulesCreate)

	adminPages.POST("/datarules/update", view.HTMLFragment, builtin.CasbinMiddlewareForPath("/api/datarule/update"), h.DatarulesUpdate)

	adminPages.POST("/datarules/delete", view.HTMLFragment, builtin.CasbinMiddlewareForPath("/api/datarule/delete"), h.DatarulesDelete)

	adminPages.POST("/datarules/bulk-delete", view.HTMLFragment, builtin.CasbinMiddlewareForPath("/api/datarule/delete"), h.DatarulesBulkDelete)

	// 语言切换只改语言 cookie 并回到原页：它不读业务数据，但仍是后台入口，
	// 鉴权对象取后台管理员的列表操作（浏览器只需已登录后台）。
	adminPages.GET("/lang", mw.PageAuthz("/api/admin/list"), AdminLangSwitch)
}

// BootstrapDataRule 在启动期注册数据域与数据权限 GORM 插件（一次）。
func BootstrapDataRule(svc *adminservice.Service, db *gorm.DB) {
	if svc == nil || db == nil {
		return
	}
	bootstrapDataRule(svc, db)
}

// AdminDeps 是 admin 模块构造与挂载所需的依赖。
type AdminDeps struct {
	Core    *appcore.Core
	DevMode bool
}

// AdminModule 是 admin 模块的装配结果：Service 供其他模块共享，Tasks 交启动层。
type AdminModule struct {
	Service *adminservice.Service

	core    *appcore.Core
	devMode bool
	tasks   []lifecycle.BackgroundTask
}

// NewAdminModule 构造 admin 服务；本模块 Model 全部由 adminservice.NewService 组合。
func NewAdminModule(d AdminDeps) *AdminModule {
	svc := adminservice.NewService(d.Core.DB)
	return &AdminModule{
		Service: svc,
		core:    d.Core,
		devMode: d.DevMode,
		tasks:   admintasks.Tasks(svc),
	}
}

// Setup 挂载 admin 的 API、后台页面、数据权限和调试登录。
func (m *AdminModule) Setup() {
	if m == nil || m.core == nil || m.core.Platform == nil {
		return
	}
	p := m.core.Platform
	BootstrapDataRule(m.Service, m.core.DB)
	SetupRoutes(p, m.Service, m.devMode)
}

// Tasks 交出 admin 的后台循环，启动与停止仍由应用启动层负责。
func (m *AdminModule) Tasks() []lifecycle.BackgroundTask {
	return m.tasks
}

// bindAdminForm 是后台页面写端点的统一表单绑定：原生 FormPost + DTO 的 tag 校验。
//
// 失败已由这里写出 400：参数错误的文案由词库给，控制器不自己拼。
func bindAdminForm[T any](c *gin.Context) (*T, bool) {
	req, err := binding.ParseForm[T](c)
	if err != nil {
		view.FailScene(c, adminErrScene, adminenums.BadRequest())
		return nil, false
	}
	return req, true
}

// rejectBulkDeleteOverLimit 在绑定之后、调用业务之前拦下超限的批量删除。
//
// 上限是**请求形状**而不是业务规则：超限整批拒绝、只回一句受控提示，
// 不返回逐条明细。service 侧的 checkBulkDeleteLimit 是同一判据的第二道。
func rejectBulkDeleteOverLimit(c *gin.Context, ids []uint64) bool {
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
