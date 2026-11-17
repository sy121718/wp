package adminhttp

import (
	"context"
	"time"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	"go_wp/internal/middleware/builtin"
	adminservice "go_wp/internal/module/admin/service"
	pagecontract "go_wp/internal/module/page/contract"
	sysconfigcontract "go_wp/internal/module/sysconfig/contract"
	"go_wp/pkg/lifecycle"
	mw "go_wp/pkg/middleware"
	"go_wp/pkg/view"
)

const (
	loginRateLimit  = 10
	loginRateWindow = time.Minute
)

// SetupAdminRoutes 只挂 API 端点：授权服务由应用启动层构造后传入。
//
// 后台页面组、工作台组、权限目录、后台任务与数据权限中间件的接线都属于
// 应用启动层，模块这里只声明接口协议与端点。
func SetupAdminRoutes(g *mw.RouteGroup, svc *adminservice.Service) {
	if g == nil || svc == nil {
		return
	}
	handle := NewHandle(svc)

	admin := g.Group("/admin")

	admin.POST("/login",
		builtin.RequestRateLimitMiddleware(loginRateLimit, loginRateWindow),
		handle.AdminLogin)

	auth := admin.Group("").Use(
		builtin.SessionAuthMiddleware(),
		builtin.CSRFMiddleware(),
		builtin.DataRuleContextMiddleware(),
	)
	{
		auth.POST("/logout", handle.AdminLogout)
		auth.GET("/profile", handle.AdminProfile)
	}

	authorized := admin.Group("").Use(
		builtin.SessionAuthMiddleware(),
		builtin.CSRFMiddleware(),
		builtin.CasbinMiddleware(),
		builtin.DataRuleContextMiddleware(),
	)
	{
		authorized.GET("/list", handle.AdminList)
		authorized.GET("/detail", handle.AdminDetail)
		authorized.POST("/create", handle.AdminCreate)
		authorized.POST("/edit", handle.AdminEdit)
		authorized.POST("/delete", handle.AdminDelete)
		authorized.GET("/role/list", handle.AdminRoleList)
		authorized.POST("/role/save", view.HTMLFragment, handle.AdminRoleSave)
		authorized.GET("/menu/list", handle.AdminMenuList)
		authorized.POST("/menu/save", view.HTMLFragment, handle.AdminMenuSave)
	}

	role := g.Group("/role").Use(
		builtin.SessionAuthMiddleware(),
		builtin.CSRFMiddleware(),
		builtin.CasbinMiddleware(),
	)
	{
		role.GET("/list", handle.RoleList)
		role.GET("/detail", handle.RoleDetail)
		role.POST("/create", handle.RoleCreate)
		role.POST("/update", handle.RoleUpdate)
		role.POST("/delete", handle.RoleDelete)
		role.GET("/menu/list", handle.RoleMenuList)
		role.POST("/menu/save", view.HTMLFragment, handle.RoleMenuSave)
		role.GET("/user/list", handle.RoleUserList)
		role.POST("/user/save", handle.RoleUserSave)
	}

	perm := g.Group("/permission").Use(
		builtin.SessionAuthMiddleware(),
		builtin.CSRFMiddleware(),
		builtin.CasbinMiddleware(),
	)
	{
		perm.GET("/list", handle.PermList)
		perm.GET("/detail", handle.PermDetail)
		perm.GET("/options", handle.PermOptions)
		perm.POST("/create", handle.PermCreate)
		perm.POST("/update", handle.PermUpdate)
		perm.POST("/delete", handle.PermDelete)
	}

	menu := g.Group("/menu").Use(
		builtin.SessionAuthMiddleware(),
		builtin.CSRFMiddleware(),
		builtin.CasbinMiddleware(),
	)
	{
		menu.GET("/tree", handle.MenuTree)
		menu.GET("/detail", handle.MenuDetail)
		menu.POST("/create", handle.MenuCreate)
		menu.POST("/update", handle.MenuUpdate)
		menu.POST("/delete", handle.MenuDelete)
	}

	dept := g.Group("/dept").Use(
		builtin.SessionAuthMiddleware(),
		builtin.CSRFMiddleware(),
		builtin.CasbinMiddleware(),
	)
	{
		dept.GET("/tree", handle.DeptTree)
		dept.GET("/detail", handle.DeptDetail)
		dept.POST("/create", handle.DeptCreate)
		dept.POST("/update", handle.DeptUpdate)
		dept.POST("/delete", handle.DeptDelete)
		dept.GET("/user/list", handle.DeptUserList)
		dept.POST("/user/save", handle.DeptUserSave)
	}

	datarule := g.Group("/datarule").Use(
		builtin.SessionAuthMiddleware(),
		builtin.CSRFMiddleware(),
		builtin.CasbinMiddleware(),
	)
	{
		datarule.GET("/list", handle.RuleList)
		datarule.GET("/detail", handle.RuleDetail)
		datarule.POST("/create", handle.RuleCreate)
		datarule.POST("/update", handle.RuleUpdate)
		datarule.POST("/delete", handle.RuleDelete)
		datarule.GET("/schema/list", handle.RuleSchemaList)
		datarule.GET("/schema/detail", handle.RuleSchemaDetail)
		datarule.GET("/assignment/list", handle.RuleAssignmentList)
		datarule.POST("/assignment/save", handle.RuleAssignmentSave)
	}

	i18nAPI := g.Group("/i18n").Use(
		builtin.SessionAuthMiddleware(),
		builtin.CSRFMiddleware(),
		builtin.CasbinMiddleware(),
	)
	{
		i18nAPI.POST("/save", view.HTMLFragment, adminI18nHandle().I18nEntryWrite)
	}
}

// SetupAdminDevLogin 挂本机一键登录入口；是否 debug 模式由应用启动层判断。
// 复用启动层已构造的 admin 服务，不在路由层再造实例。
func SetupAdminDevLogin(router *gin.Engine, svc *adminservice.Service) {
	if router == nil || svc == nil {
		return
	}
	router.GET("/admin/dev-login", NewHandle(svc).DevLogin)
}

// BootstrapDataRule 在启动期注册数据域与数据权限 GORM 插件（一次）。
func BootstrapDataRule(svc *adminservice.Service, db *gorm.DB) {
	if svc == nil || db == nil {
		return
	}
	bootstrapDataRule(svc, db)
}

// WireDataRuleDeptResolver 把部门子树解析器交给数据权限中间件；服务构造后由启动层调用一次。
//
// 解析器读的是服务里的数据权限快照，快照刷新由 admin.data_rule_snapshot 任务推进，
// 中间件拿到的是读函数而不是快照副本，刷新后自动生效。
func WireDataRuleDeptResolver(svc *adminservice.Service) {
	if svc == nil {
		return
	}
	builtin.SetDataRuleDeptResolver(svc.DeptSubtreeIDsFromSnapshot)
}

// BackgroundTasks 交出 admin 的两个后台循环；启动与停止由应用启动层负责。
func BackgroundTasks(svc *adminservice.Service) []lifecycle.BackgroundTask {
	if svc == nil {
		return nil
	}
	return []lifecycle.BackgroundTask{
		{Name: "admin.side_effect", Start: func(ctx context.Context) func() {
			return svc.StartSideEffectWorker(ctx, 0)
		}},
		{Name: "admin.data_rule_snapshot", Start: func(ctx context.Context) func() {
			return svc.StartDataRuleSnapshotAutoRefresh(ctx)
		}},
	}
}

// AdminConfig 是 admin 模块构造自身所需的依赖。
type AdminConfig struct {
	DB *gorm.DB
}

// AdminModule 是 admin 模块的装配结果：Service 供其他模块共享，Tasks 交启动层。
type AdminModule struct {
	Service *adminservice.Service

	tasks []lifecycle.BackgroundTask
	db    *gorm.DB
}

// NewAdminModule 构造 admin 服务；本模块 Model 全部由 adminservice.NewService 组合。
func NewAdminModule(c AdminConfig) *AdminModule {
	svc := adminservice.NewService(c.DB)
	return &AdminModule{
		Service: svc,
		tasks:   BackgroundTasks(svc),
		db:      c.DB,
	}
}

// AdminPageDeps 是后台页面挂载时需要的跨模块读口。
type AdminPageDeps struct {
	Pages pagecontract.PageService
	Dict  sysconfigcontract.DictReader
}

// Setup 挂载 admin 的 API、后台页面、数据权限和调试登录。
func (m *AdminModule) Setup(router *gin.Engine, api *mw.RouteGroup, adminPages *gin.RouterGroup,
	devMode bool, deps AdminPageDeps) {
	BootstrapDataRule(m.Service, m.db)
	WireDataRuleDeptResolver(m.Service)

	SetupAdminRoutes(api, m.Service)
	SetupAdminShellPages(router)
	if devMode {
		SetupAdminDevLogin(router, m.Service)
	}
	SetupAdminPages(adminPages,
		m.Service, m.Service, m.Service, m.Service, m.Service, m.Service,
		deps.Pages, deps.Dict)
}

// Tasks 交出 admin 的后台循环，启动与停止仍由应用启动层负责。
func (m *AdminModule) Tasks() []lifecycle.BackgroundTask {
	return m.tasks
}
