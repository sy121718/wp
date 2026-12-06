package orderhttp

import (
	"context"
	correctioncontract "go_wp/internal/module/correction/contract"
	inventorycontract "go_wp/internal/module/inventory/contract"
	"net/http"
	"time"

	"go_wp/pkg/web"
	"gorm.io/gorm"

	"go_wp/internal/middleware/builtin"
	fxcontract "go_wp/internal/module/fx/contract"
	membershipcontract "go_wp/internal/module/membership/contract"
	ordercontract "go_wp/internal/module/order/contract"
	ordermcp "go_wp/internal/module/order/inbound/mcp"
	ordertasks "go_wp/internal/module/order/inbound/tasks"
	orderservice "go_wp/internal/module/order/service"
	productcontract "go_wp/internal/module/product/contract"
	projectcontract "go_wp/internal/module/project/contract"
	sysconfigcontract "go_wp/internal/module/sysconfig/contract"
	usercontract "go_wp/internal/module/user/contract"
	userenums "go_wp/internal/module/user/enums"
	webhookcontract "go_wp/internal/module/webhook/contract"
	"go_wp/pkg/assignment"
	"go_wp/pkg/lifecycle"
	"go_wp/pkg/mcp"
	mw "go_wp/pkg/middleware"
	"go_wp/pkg/platform"
	pageview "go_wp/pkg/view"
)

// setupOrderRoutes 挂订单后台 API，只由 Setup 调用：服务由应用启动层构造，
// 全部端口都在构造函数里给齐。
func setupOrderRoutes(api *mw.RouteGroup, svc ordercontract.OrderService) {
	if api == nil || svc == nil {
		return
	}
	h := NewHandle(svc)

	g := api.Group("/order")

	g.GET("/list", h.ListOrders)
	g.GET("/get", h.GetOrder)
	g.GET("/item/list", h.ListItems)
	g.GET("/log/list", h.ListLogs)

	g.POST("/create", pageview.HTMLFragment, h.CreateOrder)
	g.POST("/status", pageview.HTMLFragment, h.ChangeStatus)
	g.POST("/cancel", pageview.HTMLFragment, h.CancelOrder)
	g.POST("/refund", pageview.HTMLFragment, h.RefundOrder)

	g.POST("/note", pageview.HTMLFragment, h.UpdateOrderNote)

	cg := g.Group("/coupon")
	cg.GET("/list", h.ListCoupons)
	cg.GET("/get", h.GetCoupon)
	cg.GET("/validate", h.ValidateCoupon)
	cg.GET("/redemption/list", h.ListCouponRedemptions)

	cg.GET("/count-audit", h.AuditCouponCounts)
	cg.POST("/create", pageview.HTMLFragment, h.CreateCoupon)
	cg.POST("/update", pageview.HTMLFragment, h.UpdateCoupon)
	cg.POST("/delete", pageview.HTMLFragment, h.DeleteCoupon)

	sg := g.Group("/shipment")
	sg.GET("/list", h.ListShipments)
	sg.GET("/pending", h.ListPendingShip)
	sg.GET("/form", h.ShipForm)
	sg.POST("/create", pageview.HTMLFragment, h.ShipOrder)

	carg := g.Group("/carrier")
	carg.GET("/list", h.ListCarriers)
	carg.POST("/create", pageview.HTMLFragment, h.CreateCarrier)
	carg.POST("/update", pageview.HTMLFragment, h.UpdateCarrier)

	g.GET("/currency/rate", h.GetCurrencyRate)
	g.POST("/currency/rate", pageview.HTMLFragment, h.SetCurrencyRate)

	rgp := g.Group("/return")
	rgp.GET("/list", h.ListReturns)
	rgp.GET("/get", h.GetReturn)
	rgp.POST("/approve", pageview.HTMLFragment, h.ApproveReturn)
	rgp.POST("/reject", pageview.HTMLFragment, h.RejectReturn)
	rgp.POST("/receive", pageview.HTMLFragment, h.ReceiveReturn)
}

// RegisterOrderTools 注册订单工具：查询 / 概览 / 写 / 状态 / 优惠券 / 退货 / 数据源。
// 写工具的幂等存储由应用启动层交出。
func RegisterOrderTools(tools *mcp.Registry, idem mcp.IdempotencyStore, svc ordercontract.OrderService) {
	if tools == nil || svc == nil {
		return
	}
	if orderTools, err := ordermcp.Tools(svc); err != nil {
		panic("订单模块工具装配失败：" + err.Error())
	} else if err := tools.RegisterAll(orderTools...); err != nil {
		panic("订单工具注册失败：" + err.Error())
	}

	if overviewTools, err := ordermcp.OverviewTools(svc); err != nil {
		panic("订单概览工具装配失败：" + err.Error())
	} else if err := tools.RegisterAll(overviewTools...); err != nil {
		panic("订单概览工具注册失败：" + err.Error())
	}

	orderWriter, ok := svc.(ordercontract.OrderWriter)
	if !ok {
		panic("订单模块未实现写工具所需的 CreateAdminOrder，装配缺陷")
	}
	if orderWriteTools, err := ordermcp.WriteTools(orderWriter, idem); err != nil {
		panic("订单写工具装配失败：" + err.Error())
	} else if err := tools.RegisterAll(orderWriteTools...); err != nil {
		panic("订单写工具注册失败：" + err.Error())
	}

	if orderStatusTools, err := ordermcp.StatusWriteTools(svc); err != nil {
		panic("订单状态工具装配失败：" + err.Error())
	} else if err := tools.RegisterAll(orderStatusTools...); err != nil {
		panic("订单状态工具注册失败：" + err.Error())
	}

	if couponTools, err := ordermcp.CouponTools(svc, svc, idem); err != nil {
		panic("优惠券工具装配失败：" + err.Error())
	} else if err := tools.RegisterAll(couponTools...); err != nil {
		panic("优惠券工具注册失败：" + err.Error())
	}
	if returnTools, err := ordermcp.ReturnTools(svc, svc, idem); err != nil {
		panic("退货工具装配失败：" + err.Error())
	} else if err := tools.RegisterAll(returnTools...); err != nil {
		panic("退货工具注册失败：" + err.Error())
	}
	if queryTools, err := ordermcp.QueryTools(svc); err != nil {
		panic("订单查询工具装配失败：" + err.Error())
	} else if err := tools.RegisterAll(queryTools...); err != nil {
		panic("订单查询工具注册失败：" + err.Error())
	}
}

// setupOrderPublicRoutes 挂订单访客面入口，只由 Setup 调用。
func setupOrderPublicRoutes(reg *mw.Registry, router *web.Router, svc ordercontract.VisitorOrderPort, middleware ...web.Middleware) {
	if router == nil || svc == nil {
		return
	}
	publicAPI := mw.NewRouteGroupIn(reg, router.Group("/api/site/orders", middleware...))
	h := &PublicHandle{svc: svc}
	read := publicAPI.Group("", builtin.RequestRateLimitMiddleware(90, time.Minute), RequireVisitorOrderUser())
	read.GET("", h.VisitorList)
	read.GET("/detail", h.VisitorDetail)
	read.GET("/returnable", h.VisitorReturnable)
	// 原 /returns 的读取与提交共享路径额度；界面提交也在同一个桶内。
	returns := publicAPI.Group("", mw.OperationRateLimitMiddleware(90, time.Minute), RequireVisitorOrderUser())
	returns.GET("/returns", h.VisitorReturns)
	returns.POST("/returns", h.VisitorRequestReturn)
	returns.POST("/ui/returns", pageview.HTMLFragment, h.VisitorRequestReturn)
}

func RequireVisitorOrderUser() web.Middleware {
	return func(c *web.Ctx) {
		c.SetHeader("Cache-Control", "no-store")
		if visitorOrderUserID(c) == 0 {
			pageview.FailScene(c, "user", userenums.Err(userenums.ErrNotLoggedIn))
			c.Abort()
			return
		}
		c.Next()
	}
}

// OrderProjectPort 是 order 模块所需的最小工程端口（后台任务枚举 + 页面选择器 + 优惠码存在性校验）。
type OrderProjectPort interface {
	projectcontract.ProjectIDs
	projectcontract.ProjectLister
	Exists(ctx context.Context, id string) (bool, error)
}

// OrderDeps 是 order 模块构造与挂载入口所需的全部依赖。
type OrderDeps struct {
	Platform *platform.Platform
	Projects projectcontract.ProjectReader

	Product productcontract.VariantSnapshotPort
	// ProductFacts 是商品概览的可售聚合与未配置体检（同一 products 服务实现）。
	ProductFacts    productcontract.ProductOverviewFactsPort
	Stock           ordercontract.StockOperator
	StockRows       ordercontract.StockRowLocator
	Guest           usercontract.GuestAccountProvisioner
	Webhooks        webhookcontract.Dispatcher
	Warehouses      ordercontract.WarehouseResolver
	WarehouseSource ordercontract.ReturnWarehouseSource
	StockProbe      ordercontract.ShipStockProbe
	Currencies      ordercontract.CurrencyLister
	Membership      membershipcontract.Reader

	// LinkMembership 是 membership ↔ order 真环的回边，必填。
	LinkMembership membershipcontract.PurchaseSourceLink

	// Setup 阶段后台页面与访客面所需的读口与中间件。
	Products         productcontract.ProductService
	Dict             sysconfigcontract.DictReader
	Assignables      assignment.Directory
	StockAlerts      func(ctx context.Context, projectID string) (int, error)
	PublicMiddleware []web.Middleware
	// FX 是汇率只读契约（基础层）；order 不再自持汇率表。
	FX fxcontract.Service

	// Outbound 是仓库出库单 / 退货入库单的写读端口（阶段 E 由组合根注入）。
	Outbound inventorycontract.OutboundOperator
	// Corrections 是冻结单据版本化更正框架（完结订单只走白名单更正）。
	Corrections correctioncontract.Service
}

// OrderModule 是 order 模块的装配结果：Service 供其他模块共享。
type OrderModule struct {
	Service *orderservice.Service
	Deps    OrderDeps

	tasks []lifecycle.BackgroundTask
}

// NewOrderModule 构造 order 服务，并在构造完成后回接 membership 的消费额来源。
func NewOrderModule(d OrderDeps) *OrderModule {
	if d.LinkMembership == nil {
		panic("order.NewOrderModule 缺少 LinkMembership：membership ↔ order 是构造环，必须显式回接")
	}
	svc := orderservice.NewService(orderservice.ServiceDeps{
		DB:              d.Platform.DB,
		Product:         d.Product,
		ProductFacts:    d.ProductFacts,
		Stock:           d.Stock,
		StockRows:       d.StockRows,
		Guest:           d.Guest,
		Webhooks:        d.Webhooks,
		Projects:        d.Projects,
		Warehouses:      d.Warehouses,
		WarehouseSource: d.WarehouseSource,
		StockProbe:      d.StockProbe,
		Currencies:      d.Currencies,
		Membership:      d.Membership,
		FX:              d.FX,
	})
	svc.Link(orderservice.OrderLinkDeps{Outbound: d.Outbound, Corrections: d.Corrections})
	d.LinkMembership(svc)
	return &OrderModule{Service: svc, Deps: d, tasks: ordertasks.Tasks(svc)}
}

// Setup 是 order 模块唯一出口：API、后台页面与访客面都在这里一次挂完。
func (m *OrderModule) Setup() {
	if m == nil || m.Deps.Platform == nil {
		return
	}
	p := m.Deps.Platform
	setupOrderRoutes(p.API, m.Service)
	setupOrderPages(p.AdminPages, m.Service, m.Deps.Projects, m.Deps.Products,
		m.Deps.WarehouseSource, m.Deps.Dict, m.Deps.Assignables, p.DB, m.Deps.StockAlerts)
	setupOrderPublicRoutes(p.Registry, p.Router, m.Service, m.Deps.PublicMiddleware...)
	RegisterOrderCorrections(m.Deps.Corrections, m.Service)
	if p.Tools != nil {
		m.RegisterTools(p.Tools, p.Idem)
	}
}

// setupOrderPages 挂订单后台页面组；它只由 Setup 调用。
func setupOrderPages(pages *web.Router, svc *orderservice.Service,
	projects OrderProjectPort, product productcontract.ProductService,
	warehouses ordercontract.ReturnWarehouseSource, dict sysconfigcontract.DictReader,
	assignables assignment.Directory, db *gorm.DB,
	stockAlerts func(ctx context.Context, projectID string) (int, error)) {
	if pages == nil {
		return
	}

	orderPages := NewOrderPageHandle(svc, projects, dict)
	orderPages.assignments = assignment.NewStore(db)
	orderPages.assignables = assignables
	pages.GET("/orders",
		mw.PageAuthz("/admin/orders"),
		orderPages.OrdersPage).Name("admin.order.index")
	pages.GET("/my/orders",
		mw.PageAuthz("/admin/my/orders"),
		orderPages.MyOrdersPage).Name("admin.order.mine")
	pages.GET("/orders/detail",
		allowOrderDetailPage,
		orderPages.OrderDetailPage).Name("admin.order.detail")
	pages.GET("/orders/profit", mw.PageAuthz("/admin/orders/profit"), pageview.HTMLFragment, orderPages.OrderProfitFragment).Name("admin.order.profit")
	pages.GET("/orders/assign-form",
		builtin.CasbinMiddlewareForPathAs("/admin/orders/assign", http.MethodPost),
		orderPages.OrderAssignForm).Name("admin.order.assignForm")
	pages.POST("/orders/assign",
		builtin.CasbinMiddlewareForPath("/admin/orders/assign"),
		pageview.HTMLFragment, orderPages.OrderAssignSave).Name("admin.order.assign")
	setupOrderWorkbenchPages(pages, &orderWorkbenchHandle{svc: svc, projects: projects})
	pages.GET("/orders/quick-action", pageview.HTMLFragment, orderPages.QuickOrderAction).Name("admin.order.quickAction")

	fulfil := &orderFulfilHandle{svc: svc}
	pages.POST("/orders/dispatch", builtin.CasbinMiddlewareForPath("/api/order/update"), pageview.HTMLFragment, fulfil.DispatchPackages).Name("admin.order.dispatch")
	pages.POST("/orders/replace-item", builtin.CasbinMiddlewareForPath("/api/order/update"), pageview.HTMLFragment, fulfil.ReplaceOrderItem).Name("admin.order.replaceItem")
	pages.POST("/orders/finish", builtin.CasbinMiddlewareForPath("/api/order/update"), pageview.HTMLFragment, fulfil.FinishOrder).Name("admin.order.finish")
	pages.POST("/orders/post-adjustment", builtin.CasbinMiddlewareForPath("/admin/orders/post-adjustment"), pageview.HTMLFragment, fulfil.CreatePostAdjustment).Name("admin.order.postAdjustment")
	pages.GET("/orders/finish-form", mw.PageAuthzAs("/api/order/update", http.MethodPost), pageview.HTMLFragment, orderPages.OrderFinishForm).Name("admin.order.finishForm")
	pages.GET("/orders/dispatch-form", mw.PageAuthzAs("/api/order/update", http.MethodPost), pageview.HTMLFragment, orderPages.OrderDispatchForm).Name("admin.order.dispatchForm")
	pages.GET("/orders/post-adjustment-form", mw.PageAuthzAs("/admin/orders/post-adjustment", http.MethodPost), pageview.HTMLFragment, orderPages.OrderPostAdjustmentForm).Name("admin.order.postAdjustmentForm")
	pages.GET("/orders/replace-form", mw.PageAuthzAs("/api/order/update", http.MethodPost), pageview.HTMLFragment, orderPages.OrderReplaceItemForm).Name("admin.order.replaceForm")

	// 订单概览（阶段 E 报表替换旧销售概览，不做双轨）：/admin/orders/overview 只此一处。
	ePages := &orderEPageHandle{svc: svc, projects: projects}
	pages.GET("/orders/overview", mw.PageAuthz("/admin/orders/overview"), ePages.OrderOverviewPage).Name("admin.order.overview")
	pages.GET("/orders/settings", mw.PageAuthz("/admin/orders/settings"), ePages.OrderSettingsPage).Name("admin.order.settings")
	pages.POST("/orders/settings/save", builtin.CasbinMiddlewareForPath("/api/order/update"), pageview.HTMLFragment, ePages.OrderSettingsSave).Name("admin.order.settingsSave")
	pages.GET("/products/overview", mw.PageAuthz("/admin/products/overview"), ePages.ProductOverviewPage).Name("admin.order.productsOverview")

	orderCreate := NewOrderCreatePageHandle(svc, projects, product, dict)
	pages.GET("/orders/new",
		mw.PageAuthz("/api/order/list"),
		orderCreate.OrderCreatePage).Name("admin.order.new")

	pages.POST("/orders/create",
		builtin.CasbinMiddlewareForPath("/api/order/create"),
		pageview.HTMLFragment,
		orderCreate.OrderCreateSubmit).Name("admin.order.create")

	returnPages := NewReturnPageHandle(svc, projects, warehouses, dict)
	pages.GET("/returns/detail",
		mw.PageAuthz("/admin/returns"),
		returnPages.ReturnDetailPage).Name("admin.order.returnDetail")
	pages.GET("/returns/action",
		mw.PageAuthz("/api/order/return/list"),
		returnPages.ReturnActionPage).Name("admin.order.returnAction")

	shipPages := NewOrderShipmentPageHandle(svc, projects)

	pages.GET("/orders/ship-form", builtin.CasbinMiddlewareForPathAs("/api/order/shipment/create", http.MethodPost),
		shipPages.ShipFormFragment).Name("admin.order.shipForm")

	pages.GET("/order-carriers", mw.PageAuthz("/api/order/carrier/list"),
		shipPages.OrderCarriersPage).Name("admin.order.carriers")

	pages.GET("/order-carriers/new", mw.PageAuthzAs("/api/order/carrier/create", http.MethodPost),
		shipPages.OrderCarrierNewPage).Name("admin.order.carriersNew")

	pages.GET("/order-carriers/edit", mw.PageAuthzAs("/api/order/carrier/update", http.MethodPost),
		shipPages.OrderCarrierEditPage).Name("admin.order.carriersEdit")

	pages.POST("/order-carriers/create", builtin.CasbinMiddlewareForPath("/api/order/carrier/create"),
		pageview.HTMLFragment, shipPages.OrderCarrierCreatePage).Name("admin.order.carriersCreate")

	pages.POST("/order-carriers/update", builtin.CasbinMiddlewareForPath("/api/order/carrier/update"),
		pageview.HTMLFragment, shipPages.OrderCarrierUpdatePage).Name("admin.order.carriersUpdate")

	couponPages := NewCouponPageHandle(svc, projects)
	couponPages.assignments = orderPages.assignments
	couponPages.assignables = orderPages.assignables
	pages.GET("/my/coupons",
		mw.PageAuthz("/admin/my/coupons"),
		couponPages.MyCouponsPage).Name("admin.order.myCoupons")
	pages.GET("/coupons",
		mw.PageAuthz("/api/order/coupon/list"),
		couponPages.CouponsPage).Name("admin.order.coupons")
	pages.GET("/coupons/detail",
		mw.PageAuthz("/api/order/coupon/list"),
		couponPages.CouponDetailPage).Name("admin.order.couponDetail")
	pages.GET("/coupons/assign-form",
		builtin.CasbinMiddlewareForPathAs("/admin/coupons/assign", http.MethodPost),
		couponPages.CouponAssignForm).Name("admin.order.couponAssignForm")
	pages.POST("/coupons/assign",
		builtin.CasbinMiddlewareForPath("/admin/coupons/assign"),
		pageview.HTMLFragment, couponPages.CouponAssignSave).Name("admin.order.couponAssign")

	pages.GET("/coupons/new",
		mw.PageAuthzAs("/api/order/coupon/create", http.MethodPost),
		couponPages.CouponNewPage).Name("admin.order.couponNew")
	pages.GET("/coupons/edit",
		mw.PageAuthzAs("/api/order/coupon/update", http.MethodPost),
		couponPages.CouponEditPage).Name("admin.order.couponEdit")
}

// RegisterTools 把 order 的 MCP 工具注册到应用工具表。
func (m *OrderModule) RegisterTools(tools *mcp.Registry, idem mcp.IdempotencyStore) {
	RegisterOrderTools(tools, idem, m.Service)
}

// Tasks 交出 order 的后台循环。
func (m *OrderModule) Tasks() []lifecycle.BackgroundTask {
	return m.tasks
}

func setupOrderWorkbenchPages(pages *web.Router, h *orderWorkbenchHandle) {
	pages.GET("/orders/pending", mw.PageAuthz("/admin/orders/pending"), h.PendingWorkbench).Name("admin.order.pending")
	pages.GET("/orders/completed", mw.PageAuthz("/admin/orders/completed"), h.CompletedWorkbench).Name("admin.order.completed")
	pages.POST("/orders/shipping-address", builtin.CasbinMiddlewareForPath("/admin/orders/shipping-address"), pageview.HTMLFragment, h.SaveShippingAddress).Name("admin.order.shippingAddress")
	pages.POST("/orders/bulk-finish", builtin.CasbinMiddlewareForPath("/admin/orders/bulk-finish"), pageview.HTMLFragment, h.BulkFinish).Name("admin.order.bulkFinish")
	pages.GET("/returns", mw.PageAuthz("/admin/returns"), h.AftersaleWorkbench).Name("admin.order.returns")
	pages.GET("/returns/order-lookup", builtin.CasbinMiddlewareForPath("/admin/returns/order-lookup"), h.WorkbenchOrderLookup).Name("admin.order.returnOrderLookup")
	pages.GET("/returns/new", mw.PageAuthz("/admin/returns/new"), pageview.HTMLFragment, h.AftersaleDrawer).Name("admin.order.returnNew")
	pages.POST("/returns/create", builtin.CasbinMiddlewareForPath("/admin/returns/create"), pageview.HTMLFragment, h.CreateAftersale).Name("admin.order.returnCreate")
	pages.POST("/returns/refund", builtin.CasbinMiddlewareForPath("/admin/returns/refund"), pageview.HTMLFragment, h.ConfirmAftersaleRefund).Name("admin.order.returnRefund")
	pages.POST("/returns/cancel", builtin.CasbinMiddlewareForPath("/admin/returns/cancel"), pageview.HTMLFragment, h.CancelAftersale).Name("admin.order.returnCancel")
}

// LinkRefund 接入支付模块的原路退款端口。
func (m *OrderModule) LinkRefund(port ordercontract.RefundPort) { m.Service.LinkRefund(port) }
