package adminhttp

import (
	"context"
	"strings"
	"time"

	"go_wp/config"
	"go_wp/internal/middleware/adminctx"
	"go_wp/internal/middleware/builtin"
	admincontract "go_wp/internal/module/admin/contract"
	pagecontract "go_wp/internal/module/page/contract"
	sysconfigcontract "go_wp/internal/module/sysconfig/contract"
	"go_wp/pkg/lifecycle"
	mw "go_wp/pkg/middleware"
	"go_wp/pkg/view"
	"go_wp/pkg/wiring"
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

// Assemble 是 admin 模块的装配入口。
//
// 它同时负责后台页面组的构造：页面组的权限上下文中间件需要本模块的授权服务，
// 别的模块只从容器里取成品组，不再自己拼中间件链。
func Assemble(caps *wiring.Caps) {
	db := wiring.DB(caps)
	router := wiring.Router(caps)
	reg := wiring.RouteRegistry(caps)

	svc := SetupAdminRoutes(mw.NewRouteGroupIn(reg, wiring.API(caps)), db)
	if svc == nil {
		panic("admin 模块未返回授权服务（装配缺陷）")
	}
	caps.Provide(admincontract.CapAuthzContextService, svc)
	caps.Provide(wiring.KeyAdminAuthz, svc)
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
}
