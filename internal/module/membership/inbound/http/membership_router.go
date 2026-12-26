package membershiphttp

import (
	"context"
	membershipenums "go_wp/internal/module/membership/enums"

	membershipcontract "go_wp/internal/module/membership/contract"
	membershiptasks "go_wp/internal/module/membership/inbound/tasks"
	membershipservice "go_wp/internal/module/membership/service"
	projectcontract "go_wp/internal/module/project/contract"
	"go_wp/pkg/lifecycle"
	mw "go_wp/pkg/middleware"
	"go_wp/pkg/platform"
	"go_wp/pkg/web"
)

// membershipConfig 之外的装配都走 Setup；路由函数只建 Handle 并挂端点。
//
// 消费额来源（订单模块）是构造型依赖、日结循环由启动层统一登记、MCP 工具由启动层注册。
func setupMembershipRoutes(api *web.Router, adminPages *web.Router,
	member membershipcontract.MembershipService, projects projectcontract.ProjectLister,
	customers func(ctx context.Context, ids []uint64) (map[uint64]CustomerLabel, error)) {
	if api == nil {
		return
	}
	handle := NewHandle(member, projects)

	g := api.Group("/membership").Scene(membershipErrScene)

	g.JSON().GET("/tier/list", handle.ListTiers)
	g.JSON().GET("/tier/get", handle.GetTier)
	g.SuccessFragment().POST("/tier/create", handle.CreateTier).OnSuccess(membershipenums.MsgTierCreated, "等级已创建")
	g.SuccessFragment().POST("/tier/update", handle.UpdateTier).OnSuccess(membershipenums.MsgTierUpdated, "等级已更新")
	g.SuccessFragment().POST("/tier/delete", handle.DeleteTier).OnSuccess(membershipenums.MsgTierDeleted, "等级已删除")
	g.SuccessFragment().POST("/entitlement/save", handle.SaveEntitlements).OnSuccess(membershipenums.MsgEntitlementSaved, "权益已保存")

	g.JSON().GET("/assign/list", handle.ListAssignments)
	g.SuccessFragment().POST("/assign/set", handle.AssignSet).OnSuccess(membershipenums.MsgAssignSet, "已指定会员等级（该账号不再参与自动升级）")
	g.SuccessFragment().POST("/assign/unlock", handle.AssignUnlock).OnSuccess(membershipenums.MsgAssignUnlocked, "已解除手工锁定的会员归属")

	g.JSON().GET("/resolve", handle.Resolve)

	g.Fragment().POST("/recalc", handle.Recalc)

	setupMembershipPages(adminPages, member, projects, customers)
}

// setupMembershipPages 挂载会员后台页面；它只由 setupMembershipRoutes 调用。
func setupMembershipPages(pages *web.Router, svc membershipcontract.MembershipService,
	projects projectcontract.ProjectLister,
	customers func(ctx context.Context, ids []uint64) (map[uint64]CustomerLabel, error)) {
	if pages == nil {
		return
	}
	pages = pages.Scene(membershipErrScene)
	handle := NewHandle(svc, projects).WithCustomers(customers)
	pages.GET("/membership",
		mw.PageAuthz("/api/membership/tier/list"),
		handle.MembershipPage).Name("admin.membership.index")

	// 新建/编辑都是右抽屉：渲染片段，写入走 /api/membership/tier/{create,update}。
	pages.GET("/membership/tiers/new",
		mw.PageAuthzAs("/api/membership/tier/create", "POST"),
		handle.MembershipTierNewDrawer).Fragment().Name("admin.membership.tiersNew")

	pages.GET("/membership/tiers/edit",
		mw.PageAuthzAs("/api/membership/tier/update", "POST"),
		handle.MembershipTierEditDrawer).Fragment().Name("admin.membership.tiersEdit")

	pages.GET("/membership/assignments",
		mw.PageAuthz("/api/membership/assign/list"),
		handle.MembershipAssignmentsPage).Name("admin.membership.assignments")

}

// MembershipDeps 是 membership 模块构造与挂载所需的依赖。
type MembershipDeps struct {
	Platform *platform.Platform
	Projects projectcontract.ProjectReader

	// Customers 是客户账号的只读回调：会员归属页要把 userId 显示成可读的客户。
	// 未接时页面照常渲染，只是行上只有 id。
	Customers func(ctx context.Context, ids []uint64) (map[uint64]CustomerLabel, error)
}

// MembershipModule 是 membership 模块的装配结果：Service 供其他模块共享。
type MembershipModule struct {
	Service *membershipservice.Service

	platform  *platform.Platform
	projects  projectcontract.ProjectReader
	customers func(ctx context.Context, ids []uint64) (map[uint64]CustomerLabel, error)
	tasks     []lifecycle.BackgroundTask
}

// NewMembershipModule 构造 membership 服务；消费额来源由 order 模块入口回接。
func NewMembershipModule(d MembershipDeps) *MembershipModule {
	svc := membershipservice.NewService(d.Platform.DB, d.Projects)
	return &MembershipModule{
		Service:   svc,
		platform:  d.Platform,
		projects:  d.Projects,
		customers: d.Customers,
		tasks:     membershiptasks.Tasks(svc),
	}
}

// LinkPurchaseSource 交出 membership ↔ order 真环的回边，由 order 模块入口调用。
func (m *MembershipModule) LinkPurchaseSource() membershipcontract.PurchaseSourceLink {
	return func(src membershipcontract.PurchaseSource) {
		m.Service.Link(membershipservice.LinkDeps{Purchases: src})
	}
}

// Setup 挂载 membership 的 API 端点与后台页面。
func (m *MembershipModule) Setup() {
	if m == nil || m.Service == nil || m.platform == nil {
		return
	}
	p := m.platform
	setupMembershipRoutes(p.API, p.AdminPages, m.Service, m.projects, m.customers)
}

// Tasks 交出 membership 的后台循环，启动与停止仍由应用启动层负责。
func (m *MembershipModule) Tasks() []lifecycle.BackgroundTask {
	return m.tasks
}
