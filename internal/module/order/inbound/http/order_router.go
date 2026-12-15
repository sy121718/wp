package orderhttp

import (
	"context"
	correctioncontract "go_wp/internal/module/correction/contract"
	inventorycontract "go_wp/internal/module/inventory/contract"
	"net/http"
	"time"

	fxcontract "go_wp/internal/module/fx/contract"
	mailcontract "go_wp/internal/module/mail/contract"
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
	"go_wp/pkg/web"
)

// setupOrderRoutes 挂订单后台 API，只由 Setup 调用：服务由应用启动层构造，
// 全部端口都在构造函数里给齐。
func setupOrderRoutes(api *web.Router, svc ordercontract.OrderService) {
	if api == nil || svc == nil {
		return
	}
	h := NewHandle(svc)

	g := api.Group("/order")

	g.JSON().GET("/list", h.ListOrders)
	g.JSON().GET("/get", h.GetOrder)
	g.JSON().GET("/item/list", h.ListItems)
	g.JSON().GET("/log/list", h.ListLogs)

	g.Fragment().POST("/create", h.CreateOrder)
	g.Fragment().POST("/status", h.ChangeStatus)
	g.Fragment().POST("/cancel", h.CancelOrder)
	g.Fragment().POST("/refund", h.RefundOrder)

	g.Fragment().POST("/note", h.UpdateOrderNote)

	cg := g.Group("/coupon")
	cg.JSON().GET("/list", h.ListCoupons)
	cg.JSON().GET("/get", h.GetCoupon)
	cg.JSON().GET("/validate", h.ValidateCoupon)
	cg.JSON().GET("/redemption/list", h.ListCouponRedemptions)

	cg.JSON().GET("/count-audit", h.AuditCouponCounts)
	cg.Fragment().POST("/create", h.CreateCoupon)
	cg.Fragment().POST("/update", h.UpdateCoupon)
	cg.Fragment().POST("/delete", h.DeleteCoupon)

	sg := g.Group("/shipment")
	sg.JSON().GET("/list", h.ListShipments)
	sg.JSON().GET("/pending", h.ListPendingShip)
	sg.JSON().GET("/form", h.ShipForm)
	sg.Fragment().POST("/create", h.ShipOrder)

	carg := g.Group("/carrier")
	carg.JSON().GET("/list", h.ListCarriers)
	carg.Fragment().POST("/create", h.CreateCarrier)
	carg.Fragment().POST("/update", h.UpdateCarrier)

	g.JSON().GET("/currency/rate", h.GetCurrencyRate)
	g.Fragment().POST("/currency/rate", h.SetCurrencyRate)

	rgp := g.Group("/return")
	rgp.JSON().GET("/list", h.ListReturns)
	rgp.JSON().GET("/get", h.GetReturn)
	rgp.Fragment().POST("/approve", h.ApproveReturn)
	rgp.Fragment().POST("/reject", h.RejectReturn)
	rgp.Fragment().POST("/receive", h.ReceiveReturn)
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
func setupOrderPublicRoutes(router *web.Router, svc ordercontract.VisitorOrderPort, middleware ...web.Middleware) {
	if router == nil || svc == nil {
		return
	}
	publicAPI := router.Group("/api/site/orders", middleware...)
	h := &PublicHandle{svc: svc}
	read := publicAPI.Group("", mw.RequestRateLimitMiddleware(90, time.Minute), RequireVisitorOrderUser())
	read.GET("", h.VisitorList)
	read.GET("/detail", h.VisitorDetail)
	read.GET("/returnable", h.VisitorReturnable)
	// 原 /returns 的读取与提交共享路径额度；界面提交也在同一个桶内。
	returns := publicAPI.Group("", mw.OperationRateLimitMiddleware(90, time.Minute), RequireVisitorOrderUser())
	returns.GET("/returns", h.VisitorReturns)
	returns.POST("/returns", h.VisitorRequestReturn)
	returns.Fragment().POST("/ui/returns", h.VisitorRequestReturn)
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

	Product    productcontract.CheckoutSnapshotPort
	Inventory  inventorycontract.InventoryService
	Guest      usercontract.GuestAccountProvisioner
	Webhooks   webhookcontract.Dispatcher
	Membership membershipcontract.Reader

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

	// Mail 是订单状态通知（确认/处理中/发货/完成/取消）的发送端口。
	Mail mailcontract.MailService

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
		DB:         d.Platform.DB,
		Product:    d.Product,
		Inventory:  d.Inventory,
		Guest:      d.Guest,
		Webhooks:   d.Webhooks,
		Projects:   d.Projects,
		Dict:       d.Dict,
		Membership: d.Membership,
		FX:         d.FX,
		Mail:       d.Mail,
	})
	var roleReader usercontract.UserRoleReader
	if rr, ok := d.Guest.(usercontract.UserRoleReader); ok {
		roleReader = rr
	}
	svc.Link(orderservice.OrderLinkDeps{Corrections: d.Corrections, Users: roleReader})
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
		m.Deps.Inventory, m.Deps.Dict, m.Deps.Assignables, assignment.NewStore(p.DB), m.Deps.StockAlerts)
	setupOrderPublicRoutes(p.Router, m.Service, m.Deps.PublicMiddleware...)
	RegisterOrderCorrections(m.Deps.Corrections, m.Service)
	if p.Tools != nil {
		m.RegisterTools(p.Tools, p.Idem)
	}
}

// setupOrderPages 挂订单后台页面组；它只由 Setup 调用。
func setupOrderPages(pages *web.Router, svc *orderservice.Service,
	projects OrderProjectPort, product productcontract.ProductService,
	inventory inventorycontract.InventoryService, dict sysconfigcontract.DictReader,
	assignables assignment.Directory, store *assignment.Store,
	stockAlerts func(ctx context.Context, projectID string) (int, error)) {
	if pages == nil {
		return
	}

	orderPages := NewHandle(svc, OrderPagePorts{Projects: projects, Dict: dict,
		Assignments: store, Assignables: assignables})
	pages.Page().GET("/orders",
		mw.PageAuthz("/admin/orders"),
		orderPages.OrdersPage).Name("admin.order.index")
	pages.Page().GET("/my/orders",
		mw.PageAuthz("/admin/my/orders"),
		orderPages.MyOrdersPage).Name("admin.order.mine")
	pages.Page().GET("/orders/detail",
		allowOrderDetailPage,
		orderPages.OrderDetailPage).Name("admin.order.detail")
	pages.Fragment().GET("/orders/profit", mw.PageAuthz("/admin/orders/profit"), orderPages.OrderProfitFragment).Name("admin.order.profit")
	pages.Page().GET("/orders/assign-form",
		mw.CasbinMiddlewareForPathAs("/admin/orders/assign", http.MethodPost),
		orderPages.OrderAssignForm).Name("admin.order.assignForm")
	pages.Fragment().POST("/orders/assign",
		mw.CasbinMiddlewareForPath("/admin/orders/assign"),
		orderPages.OrderAssignSave).Name("admin.order.assign")
	setupOrderWorkbenchPages(pages, &orderWorkbenchHandle{svc: svc, projects: projects})
	pages.Fragment().GET("/orders/quick-action", orderPages.QuickOrderAction).Name("admin.order.quickAction")

	fulfil := &orderFulfilHandle{svc: svc}
	pages.Fragment().POST("/orders/dispatch", mw.CasbinMiddlewareForPath("/api/order/update"), fulfil.DispatchPackages).Name("admin.order.dispatch")
	pages.Fragment().POST("/orders/replace-item", mw.CasbinMiddlewareForPath("/api/order/update"), fulfil.ReplaceOrderItem).Name("admin.order.replaceItem")
	pages.Fragment().POST("/orders/finish", mw.CasbinMiddlewareForPath("/api/order/update"), fulfil.FinishOrder).Name("admin.order.finish")
	pages.Fragment().POST("/orders/post-adjustment", mw.CasbinMiddlewareForPath("/admin/orders/post-adjustment"), fulfil.CreatePostAdjustment).Name("admin.order.postAdjustment")
	pages.Fragment().GET("/orders/finish-form", mw.PageAuthzAs("/api/order/update", http.MethodPost), orderPages.OrderFinishForm).Name("admin.order.finishForm")
	pages.Fragment().GET("/orders/dispatch-form", mw.PageAuthzAs("/api/order/update", http.MethodPost), orderPages.OrderDispatchForm).Name("admin.order.dispatchForm")
	pages.Fragment().GET("/orders/post-adjustment-form", mw.PageAuthzAs("/admin/orders/post-adjustment", http.MethodPost), orderPages.OrderPostAdjustmentForm).Name("admin.order.postAdjustmentForm")
	pages.Fragment().GET("/orders/replace-form", mw.PageAuthzAs("/api/order/update", http.MethodPost), orderPages.OrderReplaceItemForm).Name("admin.order.replaceForm")

	// 订单概览（阶段 E 报表替换旧销售概览，不做双轨）：/admin/orders/overview 只此一处。
	ePages := NewHandle(svc, OrderPagePorts{Projects: projects, Settings: svc})
	pages.Page().GET("/orders/overview", mw.PageAuthz("/admin/orders/overview"), ePages.OrderOverviewPage).Name("admin.order.overview")
	pages.Page().GET("/orders/settings", mw.PageAuthz("/admin/orders/settings"), ePages.OrderSettingsPage).Name("admin.order.settings")
	pages.Fragment().POST("/orders/settings/save", mw.CasbinMiddlewareForPath("/api/order/update"), ePages.OrderSettingsSave).Name("admin.order.settingsSave")
	pages.Fragment().POST("/orders/settings/notify/save", mw.CasbinMiddlewareForPath("/admin/orders/settings/notify/save"), ePages.OrderNotifySettingsSave).Name("admin.order.settingsNotifySave")
	pages.Page().GET("/discounts", mw.PageAuthz("/admin/discounts"), ePages.DiscountRulesPage).Name("admin.order.discounts")
	pages.Fragment().GET("/discounts/drawer", mw.PageAuthz("/admin/discounts"), ePages.DiscountRuleDrawer).Name("admin.order.discountsDrawer")
	pages.Fragment().POST("/discounts/save", mw.CasbinMiddlewareForPath("/admin/discounts/save"), ePages.DiscountRuleSave).Name("admin.order.discountsSave")
	pages.Fragment().POST("/discounts/delete", mw.CasbinMiddlewareForPath("/admin/discounts/delete"), ePages.DiscountRuleDelete).Name("admin.order.discountsDelete")
	pages.Page().GET("/products/overview", mw.PageAuthz("/admin/products/overview"), ePages.ProductOverviewPage).Name("admin.order.productsOverview")
	pages.Fragment().GET("/products/overview/split", mw.PageAuthz("/admin/products/overview"), ePages.ProductOverviewSplit).Name("admin.order.productsOverviewSplit")

	avail, _ := product.(productcontract.VariantAvailabilityLookupPort)
	orderCreate := NewHandle(svc, OrderPagePorts{Projects: projects, Catalog: product, Availability: avail, Dict: dict})
	pages.Page().GET("/orders/new",
		mw.PageAuthz("/api/order/list"),
		orderCreate.OrderCreatePage).Name("admin.order.new")

	pages.Fragment().POST("/orders/create",
		mw.CasbinMiddlewareForPath("/api/order/create"),
		orderCreate.OrderCreateSubmit).Name("admin.order.create")

	returnPages := NewHandle(svc, OrderPagePorts{Projects: projects, Inventory: inventory, Dict: dict})
	pages.Page().GET("/returns/detail",
		mw.PageAuthz("/admin/returns"),
		returnPages.ReturnDetailPage).Name("admin.order.returnDetail")
	pages.Page().GET("/returns/action",
		mw.PageAuthz("/api/order/return/list"),
		returnPages.ReturnActionPage).Name("admin.order.returnAction")

	shipPages := NewHandle(svc, OrderPagePorts{Projects: projects})

	pages.Page().GET("/orders/ship-form", mw.CasbinMiddlewareForPathAs("/api/order/shipment/create", http.MethodPost),
		shipPages.ShipFormFragment).Name("admin.order.shipForm")

	pages.Page().GET("/order-carriers", mw.PageAuthz("/api/order/carrier/list"),
		shipPages.OrderCarriersPage).Name("admin.order.carriers")

	pages.Fragment().GET("/order-carriers/new", mw.PageAuthzAs("/api/order/carrier/create", http.MethodPost),
		shipPages.OrderCarrierNewDrawer).Name("admin.order.carriersNew")

	pages.Fragment().GET("/order-carriers/form", mw.PageAuthzAs("/api/order/carrier/update", http.MethodPost),
		shipPages.OrderCarrierEditDrawer).Name("admin.order.carriersEdit")

	pages.Fragment().POST("/order-carriers/create", mw.CasbinMiddlewareForPath("/api/order/carrier/create"),
		shipPages.OrderCarrierCreatePage).Name("admin.order.carriersCreate")

	pages.Fragment().POST("/order-carriers/update", mw.CasbinMiddlewareForPath("/api/order/carrier/update"),
		shipPages.OrderCarrierUpdatePage).Name("admin.order.carriersUpdate")

	// 删除复用 carrier/update 的权限码（同属承运商维护）：没有历史发货单引用才允许删。
	pages.Fragment().POST("/order-carriers/delete", mw.CasbinMiddlewareForPath("/api/order/carrier/update"),
		shipPages.OrderCarrierDeletePage).Name("admin.order.carriersDelete")
	pages.Fragment().POST("/order-carriers/bulk-status", mw.CasbinMiddlewareForPath("/api/order/carrier/update"),
		shipPages.OrderCarriersBulkStatus).Name("admin.order.carriersBulkStatus")
	pages.Fragment().POST("/order-carriers/bulk-delete", mw.CasbinMiddlewareForPath("/api/order/carrier/update"),
		shipPages.OrderCarriersBulkDelete).Name("admin.order.carriersBulkDelete")

	couponPages := NewHandle(svc, OrderPagePorts{CouponProjects: projects,
		Assignments: store, Assignables: assignables})
	pages.Page().GET("/my/coupons",
		mw.PageAuthz("/admin/my/coupons"),
		couponPages.MyCouponsPage).Name("admin.order.myCoupons")
	pages.Page().GET("/coupons",
		mw.PageAuthz("/api/order/coupon/list"),
		couponPages.CouponsPage).Name("admin.order.coupons")
	pages.Page().GET("/coupons/detail",
		mw.PageAuthz("/api/order/coupon/list"),
		couponPages.CouponDetailPage).Name("admin.order.couponDetail")
	pages.Page().GET("/coupons/assign-form",
		mw.CasbinMiddlewareForPathAs("/admin/coupons/assign", http.MethodPost),
		couponPages.CouponAssignForm).Name("admin.order.couponAssignForm")
	pages.Fragment().POST("/coupons/assign",
		mw.CasbinMiddlewareForPath("/admin/coupons/assign"),
		couponPages.CouponAssignSave).Name("admin.order.couponAssign")

	pages.Fragment().GET("/coupons/new",
		mw.PageAuthzAs("/api/order/coupon/create", http.MethodPost),
		couponPages.CouponNewDrawer).Name("admin.order.couponNew")
	pages.Fragment().GET("/coupons/form",
		mw.PageAuthzAs("/api/order/coupon/update", http.MethodPost),
		couponPages.CouponEditDrawer).Name("admin.order.couponEdit")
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
	pages.Page().GET("/orders/pending", mw.PageAuthz("/admin/orders/pending"), h.PendingWorkbench).Name("admin.order.pending")
	pages.Page().GET("/orders/completed", mw.PageAuthz("/admin/orders/completed"), h.CompletedWorkbench).Name("admin.order.completed")
	pages.Fragment().POST("/orders/shipping-address", mw.CasbinMiddlewareForPath("/admin/orders/shipping-address"), h.SaveShippingAddress).Name("admin.order.shippingAddress")
	pages.Fragment().POST("/orders/bulk-finish", mw.CasbinMiddlewareForPath("/admin/orders/bulk-finish"), h.BulkFinish).Name("admin.order.bulkFinish")
	pages.Page().GET("/returns", mw.PageAuthz("/admin/returns"), h.AftersaleWorkbench).Name("admin.order.returns")
	pages.Page().GET("/returns/order-lookup", mw.CasbinMiddlewareForPath("/admin/returns/order-lookup"), h.WorkbenchOrderLookup).Name("admin.order.returnOrderLookup")
	pages.Fragment().GET("/returns/new", mw.PageAuthz("/admin/returns/new"), h.AftersaleDrawer).Name("admin.order.returnNew")
	pages.Fragment().POST("/returns/create", mw.CasbinMiddlewareForPath("/admin/returns/create"), h.CreateAftersale).Name("admin.order.returnCreate")
	pages.Fragment().POST("/returns/refund", mw.CasbinMiddlewareForPath("/admin/returns/refund"), h.ConfirmAftersaleRefund).Name("admin.order.returnRefund")
	pages.Fragment().POST("/returns/cancel", mw.CasbinMiddlewareForPath("/admin/returns/cancel"), h.CancelAftersale).Name("admin.order.returnCancel")
}

// LinkRefund 接入支付模块的原路退款端口。
func (m *OrderModule) LinkRefund(port ordercontract.RefundPort) { m.Service.LinkRefund(port) }
