package adminhttp

import (
	"context"
	"strings"
	"time"

	"github.com/gin-gonic/gin"

	"go_wp/config"
	"go_wp/internal/middleware/adminctx"
	"go_wp/internal/middleware/builtin"
	admincontract "go_wp/internal/module/admin/contract"
	adminservice "go_wp/internal/module/admin/service"
	aicontract "go_wp/internal/module/ai/contract"
	pagecontract "go_wp/internal/module/page/contract"
	sysconfigcontract "go_wp/internal/module/sysconfig/contract"
	"go_wp/pkg/lifecycle"
	mw "go_wp/pkg/middleware"
	"go_wp/pkg/view"
	"go_wp/pkg/wiring"
)

const (
	loginRateLimit  = 10
	loginRateWindow = time.Minute
)

// adminSideEffectStarter 是 admin 模块的副作用重放入口。
type adminSideEffectStarter interface {
	StartSideEffectWorker(ctx context.Context, interval time.Duration) func()
}

// dataRuleSnapshotPort 是 admin 模块的数据权限快照端口。
type dataRuleSnapshotPort interface {
	LoadDataRuleSnapshot(ctx context.Context) error
	StartDataRuleSnapshotAutoRefresh(ctx context.Context) func()
	DeptSubtreeIDsFromSnapshot(deptID uint64) []uint64
}

// init 登记 admin 的授权服务；权限目录与两个后台页面组都是它的派生物，
// 取用时先确保服务已构造（group 的中间件链需要授权服务实例）。
func init() {
	wiring.Register[admincontract.AuthzContextService](admincontract.CapAuthzContextService, SetupAdminRoutes)
	wiring.Register[aicontract.PermDirectory](wiring.KeyPermDirectory, func(c *wiring.Caps) aicontract.PermDirectory {
		wiring.Must[admincontract.AuthzContextService](c, admincontract.CapAuthzContextService)
		v, ok := c.Get(wiring.KeyPermDirectory)
		if !ok {
			panic("admin 模块未交出权限目录（装配缺陷）")
		}
		return v.(aicontract.PermDirectory)
	})
	wiring.Register[*gin.RouterGroup](wiring.KeyAdminPages, func(c *wiring.Caps) *gin.RouterGroup {
		wiring.Must[admincontract.AuthzContextService](c, admincontract.CapAuthzContextService)
		v, ok := c.Get(wiring.KeyAdminPages)
		if !ok {
			panic("admin 模块未交后台页面组（装配缺陷）")
		}
		return v.(*gin.RouterGroup)
	})
	wiring.Register[*gin.RouterGroup](wiring.KeyWorkbenchPages, func(c *wiring.Caps) *gin.RouterGroup {
		wiring.Must[admincontract.AuthzContextService](c, admincontract.CapAuthzContextService)
		v, ok := c.Get(wiring.KeyWorkbenchPages)
		if !ok {
			panic("admin 模块未交工作台页面组（装配缺陷）")
		}
		return v.(*gin.RouterGroup)
	})
}

// SetupAdminRoutes 构造授权服务、挂后台增删改查接口与两个受保护页面组。
func SetupAdminRoutes(caps *wiring.Caps) admincontract.AuthzContextService {
	rg := mw.NewRouteGroupIn(wiring.RouteRegistry(caps), wiring.API(caps))
	db := wiring.DB(caps)

	concrete := adminservice.NewService(db)
	handle := NewHandle(concrete)
	var svc admincontract.AuthzContextService = concrete

	bootstrapDataRule(concrete, db)

	admin := rg.Group("/admin")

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

	role := rg.Group("/role").Use(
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

	perm := rg.Group("/permission").Use(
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

	menu := rg.Group("/menu").Use(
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

	dept := rg.Group("/dept").Use(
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

	datarule := rg.Group("/datarule").Use(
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

	i18nAPI := rg.Group("/i18n").Use(
		builtin.SessionAuthMiddleware(),
		builtin.CSRFMiddleware(),
		builtin.CasbinMiddleware(),
	)
	{
		i18nAPI.POST("/save", view.HTMLFragment, adminI18nHandle().I18nEntryWrite)
	}

	caps.Provide(admincontract.CapAuthzContextService, svc)
	caps.Provide(wiring.KeyPermDirectory, NewPermDirectory(svc))

	starter, ok := svc.(adminSideEffectStarter)
	if !ok {
		panic("admin 模块未实现副作用重放任务（装配缺陷：策略重载与会话吊销无法补做）")
	}
	caps.AddTasks(lifecycle.BackgroundTask{Name: "admin.side_effect", Start: func(ctx context.Context) func() {
		return starter.StartSideEffectWorker(ctx, 0)
	}})

	snap, ok := svc.(dataRuleSnapshotPort)
	if !ok {
		panic("admin 模块未实现数据权限快照端口（装配缺陷：部门快照无法注入中间件）")
	}
	caps.AddTasks(lifecycle.BackgroundTask{Name: "admin.data_rule_snapshot", Start: func(ctx context.Context) func() {
		return snap.StartDataRuleSnapshotAutoRefresh(ctx)
	}})
	builtin.SetDataRuleDeptResolver(snap.DeptSubtreeIDsFromSnapshot)

	// 后台页面组与工作台组：协议与鉴权链在这里定一次。
	router := wiring.Router(caps)
	adminPages := router.Group("/admin",
		view.HTMLPage,
		builtin.SessionAuthMiddleware(), builtin.CSRFMiddleware(),
		adminctx.PermContextMiddleware(svc))
	workbenchPages := router.Group("",
		view.HTMLPage,
		builtin.SessionAuthMiddleware(), builtin.CSRFMiddleware(),
		adminctx.PermContextMiddleware(svc))
	caps.Provide(wiring.KeyAdminPages, adminPages)
	caps.Provide(wiring.KeyWorkbenchPages, workbenchPages)

	if v, err := config.GetViper(); err == nil && strings.EqualFold(v.GetString("server.mode"), "debug") {
		router.GET("/admin/dev-login", DevLoginHandler(db))
	}

	SetupAdminShellPages(router)

	// 管理员页面需要页面服务（列表里的页面关联）与系统配置字典：两者都由
	// 别的模块提供，延迟到 Resolve 时连接。
	adminCRUD, ok := svc.(interface {
		admincontract.AdminService
		admincontract.RoleService
		admincontract.PermService
		admincontract.MenuService
		admincontract.DeptService
		admincontract.RuleService
	})
	if !ok {
		panic("admin 模块未实现后台增删改查契约组（装配缺陷）")
	}
	wiring.Require[pagecontract.PageService](caps, pagecontract.CapPageService, "后台管理员页面需要页面服务", func(pages pagecontract.PageService) error {
		dict := wiring.Must[sysconfigcontract.DictReader](caps, wiring.KeySysConfigDict)
		SetupAdminPages(wiring.RouteRegistry(caps), wiring.AdminPages(caps),
			adminCRUD, adminCRUD, adminCRUD, adminCRUD, adminCRUD, adminCRUD, pages, dict)
		return nil
	})

	return svc
}
