package membershiphttp

import (
	"go_wp/internal/middleware/builtin"
	membershipcontract "go_wp/internal/module/membership/contract"
	membershipmcp "go_wp/internal/module/membership/inbound/mcp"
	membershiptasks "go_wp/internal/module/membership/inbound/tasks"
	membershipservice "go_wp/internal/module/membership/service"
	projectcontract "go_wp/internal/module/project/contract"
	"go_wp/pkg/lifecycle"
	"go_wp/pkg/mcp"
	mw "go_wp/pkg/middleware"
	"go_wp/pkg/platform"
	pageview "go_wp/pkg/view"
	"go_wp/pkg/web"
)

// membershipConfig 之外的装配都走 Setup；路由函数只建 Handle 并挂端点。
//
// 消费额来源（订单模块）是构造型依赖、日结循环由启动层统一登记、MCP 工具由启动层注册。
func setupMembershipRoutes(api *mw.RouteGroup, adminPages *web.Router,
	member membershipcontract.MembershipService, projects projectcontract.ProjectLister) {
	if api == nil {
		return
	}
	handle := NewHandle(member)

	g := api.Group("/membership")

	g.GET("/tier/list", handle.ListTiers)
	g.GET("/tier/get", handle.GetTier)
	g.POST("/tier/create", pageview.HTMLFragment, handle.CreateTier)
	g.POST("/tier/update", pageview.HTMLFragment, handle.UpdateTier)
	g.POST("/tier/delete", pageview.HTMLFragment, handle.DeleteTier)
	g.POST("/entitlement/save", pageview.HTMLFragment, handle.SaveEntitlements)

	g.GET("/assign/list", handle.ListAssignments)
	g.POST("/assign/set", pageview.HTMLFragment, handle.AssignSet)
	g.POST("/assign/unlock", pageview.HTMLFragment, handle.AssignUnlock)

	g.GET("/resolve", handle.Resolve)

	g.POST("/recalc", pageview.HTMLFragment, handle.Recalc)

	setupMembershipPages(adminPages, member, projects)
}

// setupMembershipPages 挂载会员后台页面；它只由 setupMembershipRoutes 调用。
func setupMembershipPages(pages *web.Router, svc membershipcontract.MembershipService,
	projects projectcontract.ProjectLister) {
	if pages == nil {
		return
	}
	pageHandle := NewMembershipPageHandle(svc, projects)
	pages.GET("/membership",
		mw.PageAuthz("/api/membership/tier/list"),
		pageHandle.MembershipPage).Name("admin.membership.index")

	pages.GET("/membership/tiers/new",
		mw.PageAuthzAs("/api/membership/tier/create", "POST"),
		pageHandle.MembershipTierNewPage).Name("admin.membership.tiersNew")

	pages.POST("/membership/tiers/create",
		builtin.CasbinMiddlewareForPath("/api/membership/tier/create"),
		pageview.HTMLFragment, pageHandle.MembershipTierCreatePage).Name("admin.membership.tiersCreate")

	pages.GET("/membership/tiers/edit",
		mw.PageAuthzAs("/api/membership/tier/update", "POST"),
		pageHandle.MembershipTierEditPage).Name("admin.membership.tiersEdit")

	pages.GET("/membership/assignments",
		mw.PageAuthz("/api/membership/assign/list"),
		pageHandle.MembershipAssignmentsPage).Name("admin.membership.assignments")

}

// MembershipDeps 是 membership 模块构造与挂载所需的依赖。
type MembershipDeps struct {
	Platform *platform.Platform
	Projects projectcontract.ProjectReader
}

// MembershipModule 是 membership 模块的装配结果：Service 供其他模块共享。
type MembershipModule struct {
	Service *membershipservice.Service

	platform *platform.Platform
	projects projectcontract.ProjectReader
	tasks    []lifecycle.BackgroundTask
}

// NewMembershipModule 构造 membership 服务；消费额来源由 order 模块入口回接。
func NewMembershipModule(d MembershipDeps) *MembershipModule {
	svc := membershipservice.NewService(d.Platform.DB, d.Projects)
	return &MembershipModule{
		Service:  svc,
		platform: d.Platform, projects: d.Projects,
		tasks: membershiptasks.Tasks(svc),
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
	setupMembershipRoutes(p.API, p.AdminPages, m.Service, m.projects)
	if p.Tools != nil {
		if err := m.RegisterTools(p.Tools); err != nil {
			panic("membership 工具注册失败: " + err.Error())
		}
	}
}

// RegisterTools 把 membership 的 MCP 工具注册到应用工具表。
func (m *MembershipModule) RegisterTools(reg *mcp.Registry) error {
	return membershipmcp.RegisterMembershipTools(reg, m.Service)
}

// Tasks 交出 membership 的后台循环，启动与停止仍由应用启动层负责。
func (m *MembershipModule) Tasks() []lifecycle.BackgroundTask {
	return m.tasks
}
