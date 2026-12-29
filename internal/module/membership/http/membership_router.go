package membershiphttp

import (
	membershipcontract "go_wp/internal/module/membership/contract"
	membershipenums "go_wp/internal/module/membership/enums"
	membershipservice "go_wp/internal/module/membership/service"
	membershiptasks "go_wp/internal/module/membership/tasks"
	productcontract "go_wp/internal/module/product/contract"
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
	member membershipcontract.MembershipService, projects projectcontract.ProjectLister) {
	if api == nil {
		return
	}
	handle := NewHandle(member, projects)

	g := api.Group("/membership").Scene(membershipErrScene)

	g.JSON().GET("/tier/get", handle.GetTier)
	g.POST("/tier/create", handle.CreateTier).OnSuccess(membershipenums.MsgTierCreated, "等级已创建")
	g.POST("/tier/update", handle.UpdateTier).OnSuccess(membershipenums.MsgTierUpdated, "等级已更新")
	g.POST("/tier/delete", handle.DeleteTier).OnSuccess(membershipenums.MsgTierDeleted, "等级已删除")
	g.POST("/entitlement/save", handle.SaveEntitlements).OnSuccess(membershipenums.MsgEntitlementSaved, "权益已保存")

	g.JSON().GET("/assign/list", handle.ListAssignments)
	g.POST("/assign/set", mw.PageAuthzAs("/api/membership/assign/set", "POST"), mw.PageAuthzAs("/api/customer/list", "GET"), mw.PageAuthzAs("/admin/membership", "GET"), handle.AssignSet).OnSuccess(membershipenums.MsgAssignSet, "已指定会员等级，未到期前保留手工设置")
	g.POST("/assign/unlock", mw.PageAuthzAs("/api/membership/assign/unlock", "POST"), mw.PageAuthzAs("/api/customer/list", "GET"), handle.AssignUnlock).OnSuccess(membershipenums.MsgAssignUnlocked, "已恢复自动定级并重新评估")

	g.JSON().GET("/resolve", handle.Resolve)

	g.Fragment().POST("/recalc", handle.Recalc)

	setupMembershipPages(adminPages, member, projects)
}

// setupMembershipPages 挂载会员后台页面；它只由 setupMembershipRoutes 调用。
func setupMembershipPages(pages *web.Router, svc membershipcontract.MembershipService,
	projects projectcontract.ProjectLister) {
	if pages == nil {
		return
	}
	pages = pages.Scene(membershipErrScene)
	handle := NewHandle(svc, projects)
	pages.GET("/membership",
		mw.RouteAuthz(),
		handle.MembershipPage).Name("admin.membership.index")

	pages.GET("/membership/content", mw.PageAuthz("/admin/membership/content"), web.PrivateNoStore, handle.ContentCatalog).Page("admin/membership/content.html")
	pages.POST("/membership/content/save", mw.PageAuthzAs("/admin/membership/content/save", "POST"), handle.SaveContent)

	// 新建/编辑都是右抽屉：渲染片段，写入走 /api/membership/tier/{create,update}。
	pages.GET("/membership/tiers/new",
		mw.PageAuthzAs("/api/membership/tier/create", "POST"),
		handle.MembershipTierNewDrawer).Fragment().Name("admin.membership.tiersNew")

	pages.GET("/membership/tiers/edit",
		mw.PageAuthzAs("/api/membership/tier/update", "POST"),
		handle.MembershipTierEditDrawer).Fragment().Name("admin.membership.tiersEdit")

}

// MembershipDeps 是 membership 模块构造与挂载所需的依赖。
type MembershipDeps struct {
	Features projectcontract.FeatureReader

	Platform *platform.Platform
	Projects projectcontract.ProjectReader

	Users            membershipservice.MembershipUsers
	PublicMiddleware []web.Middleware `wire:"visitorIdentity"`
}

// MembershipModule 是 membership 模块的装配结果：Service 供其他模块共享。
type MembershipModule struct {
	features projectcontract.FeatureReader
	Service  *membershipservice.Service

	platform *platform.Platform
	projects projectcontract.ProjectReader
	tasks    []lifecycle.BackgroundTask
	public   []web.Middleware
}

// NewMembershipModule 构造 membership 服务；消费额来源由 order 模块入口回接。
func NewMembershipModule(d MembershipDeps) *MembershipModule {
	svc := membershipservice.NewService(d.Platform.DB, d.Projects, d.Users)
	return &MembershipModule{
		Service: svc, features: d.Features,
		platform: d.Platform,
		projects: d.Projects,
		tasks:    membershiptasks.Tasks(svc),
		public:   d.PublicMiddleware,
	}
}

// LinkPurchaseSource 交出 membership ↔ order 真环的回边，由 order 模块入口调用。
func (m *MembershipModule) LinkPurchaseSource(sites projectcontract.SiteReader, products productcontract.BasicProductReader) membershipcontract.PurchaseSourceLink {
	return func(src membershipcontract.PurchaseSource) {
		m.Service.Link(membershipservice.LinkDeps{Features: m.features, Purchases: src, ContentOrders: src, Sites: sites, Products: products})
	}
}

// Setup 挂载 membership 的 API 端点与后台页面。
func (m *MembershipModule) Setup() {
	if m == nil || m.Service == nil || m.platform == nil {
		return
	}
	p := m.platform
	setupMembershipRoutes(p.API, p.AdminPages, m.Service, m.projects)
	if p.Router != nil {
		h := NewHandle(m.Service, m.projects)
		p.Router.Scene(membershipErrScene).Group("/api/site/membership", m.public...).GET("/card", web.PrivateNoStore, h.Library).Fragment("site/membership_card.html")
	}
}

// Tasks 交出 membership 的后台循环，启动与停止仍由应用启动层负责。
func (m *MembershipModule) Tasks() []lifecycle.BackgroundTask {
	return m.tasks
}
