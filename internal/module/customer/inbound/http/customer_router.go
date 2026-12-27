package customerhttp

import (
	"net/http"

	cartcontract "go_wp/internal/module/cart/contract"
	membershipcontract "go_wp/internal/module/membership/contract"
	ordercontract "go_wp/internal/module/order/contract"
	projectcontract "go_wp/internal/module/project/contract"
	usercontract "go_wp/internal/module/user/contract"
	mw "go_wp/pkg/middleware"
	"go_wp/pkg/platform"
	"go_wp/pkg/web"
)

// CustomerOrderReader 汇集客户后台所需的订单读口，不暴露订单写入能力。
type CustomerOrderReader interface {
	ordercontract.CustomerOrderSummaryReader
	ordercontract.CustomerGrowthReader
	ordercontract.CustomerSegmentReader
	ordercontract.CustomerRfmReader
	ordercontract.CustomerCohortReader
	ordercontract.CustomerActivityReader
}

type CustomerDeps struct {
	Platform        *platform.Platform
	Users           usercontract.CustomerAdminPort
	Orders          CustomerOrderReader
	Projects        projectcontract.ProjectLister
	Membership      membershipcontract.Reader
	MembershipAdmin membershipcontract.AssignmentAdminPort
	MembershipTiers membershipcontract.TierAdminPort
	AbandonedCarts  cartcontract.AbandonedCartMonitorReader
	ChurnMonitor    ordercontract.CustomerChurnMonitorReader
}

// CustomerLinkDeps 用于组合根在后续模块就位后补接可选只读端口（如 cart 在 customer 之后构造）。
type CustomerLinkDeps struct {
	AbandonedCarts cartcontract.AbandonedCartMonitorReader
	ChurnMonitor   ordercontract.CustomerChurnMonitorReader
}

type CustomerModule struct {
	platform *platform.Platform
	handle   *CustomerHandle
}

func NewCustomerModule(d CustomerDeps) *CustomerModule {
	return &CustomerModule{platform: d.Platform, handle: NewCustomerHandle(d)}
}

// Link 补接晚于 customer 构造的只读依赖（如 cart 弃购监控读口）。
func (m *CustomerModule) Link(d CustomerLinkDeps) {
	if m == nil || m.handle == nil {
		return
	}
	m.handle.linkChurnMonitor(d.AbandonedCarts, d.ChurnMonitor)
}

func (m *CustomerModule) Setup() {
	if m == nil || m.platform == nil {
		return
	}
	setupCustomerAdminRoutes(m.platform.API, m.handle)
	setupCustomerPages(m.platform.AdminPages, m.handle)
}

func setupCustomerAdminRoutes(rg *web.Router, h *CustomerHandle) {
	if rg == nil || h == nil {
		return
	}

	g := rg.Group("/customer").Scene(userCustomerErrScene)
	g.JSON().GET("/list", h.ListCustomers)
	g.JSON().GET("/get", h.GetCustomer)
	g.Fragment().POST("/create", h.CreateCustomer)
	g.Fragment().POST("/status", h.SetCustomerStatus)
	g.Fragment().POST("/unlock", h.UnlockCustomer)
	g.SuccessFragment().POST("/bulk-status", h.BulkCustomerStatus)
	g.SuccessFragment().POST("/bulk-unlock", h.BulkCustomerUnlock)
}

func setupCustomerPages(pages *web.Router, h *CustomerHandle) {
	if pages == nil {
		return
	}
	pages = pages.Scene(userErrScene)
	pages.GET("/customers",
		mw.PageAuthz("/api/customer/list"),
		h.CustomersPage).Name("admin.user.customers")
	pages.Stream().GET("/customers/export",
		web.NoStore,
		mw.PageAuthz("/api/user/customer/export"),
		h.CustomersExport).Name("admin.user.customersExport")

	pages.GET("/customers/overview",
		mw.PageAuthz("/api/customer/list"),
		h.CustomerOverviewPage).Name("admin.user.customersOverview")
	mw.GuardFragment(pages.Fragment().GET("/customers/overview/rfm",
		h.CustomerRfmPanelFragment).Name("admin.user.customersOverviewRfm"), "/api/customer/list")

	pages.GET("/customers/rfm",
		mw.PageAuthz("/api/customer/list"),
		h.CustomerRfmPage).Name("admin.user.customersRfm")

	pages.GET("/customers/cohort",
		mw.PageAuthz("/api/customer/list"),
		h.CustomerCohortPage).Name("admin.user.customersCohort")

	pages.GET("/customers/activity",
		mw.PageAuthz("/api/customer/list"),
		h.CustomerActivityPage).Name("admin.user.customersActivity")

	pages.GET("/customers/churn",
		mw.PageAuthz("/admin/customers/churn"),
		h.CustomerChurnPage).Name("admin.user.customersChurn")

	pages.GET("/customers/detail",
		mw.PageAuthz("/api/customer/list"),
		h.CustomerDetailPage).Name("admin.user.customersDetail")

	pages.GET("/customers/membership/edit",
		mw.PageAuthzAs("/api/membership/assign/set", http.MethodPost),
		mw.PageAuthz("/api/customer/list"),
		mw.PageAuthz("/api/membership/tier/list"),
		h.CustomerMembershipEditDrawer).Fragment().Name("admin.user.customersMembershipEdit")

	// 新建客户抽屉：绑定建客写权限，与列表页新建按钮一致。
	pages.GET("/customers/new",
		mw.PageAuthzAs("/api/customer/create", http.MethodPost),
		h.CustomerNewDrawer).Fragment().Name("admin.user.customersNew")
}
