package orderhttp

import (
	"context"
	correctioncontract "go_wp/internal/module/correction/contract"
	giftcardcontract "go_wp/internal/module/giftcard/contract"
	inventorycontract "go_wp/internal/module/inventory/contract"
	orderenums "go_wp/internal/module/order/enums"
	"net/http"
	"time"

	fxcontract "go_wp/internal/module/fx/contract"
	mailcontract "go_wp/internal/module/mail/contract"
	mediacontract "go_wp/internal/module/media/contract"
	membershipcontract "go_wp/internal/module/membership/contract"
	ordercontract "go_wp/internal/module/order/contract"
	orderdto "go_wp/internal/module/order/dto"
	orderservice "go_wp/internal/module/order/service"
	ordertasks "go_wp/internal/module/order/tasks"
	productcontract "go_wp/internal/module/product/contract"
	projectcontract "go_wp/internal/module/project/contract"
	sysconfigcontract "go_wp/internal/module/sysconfig/contract"
	usercontract "go_wp/internal/module/user/contract"
	userenums "go_wp/internal/module/user/enums"
	webhookcontract "go_wp/internal/module/webhook/contract"
	"go_wp/pkg/assignment"
	"go_wp/pkg/lifecycle"
	mw "go_wp/pkg/middleware"
	"go_wp/pkg/platform"
	pageview "go_wp/pkg/view"
	"go_wp/pkg/web"
	"go_wp/pkg/web/actor"
)

// setupOrderRoutes 挂订单后台 API，只由 Setup 调用：服务由应用启动层构造，
// 全部端口都在构造函数里给齐。
func setupOrderRoutes(api *web.Router, svc ordercontract.OrderService) {
	if api == nil || svc == nil {
		return
	}
	h := NewHandle(svc)

	g := api.Scene(orderErrScene).Group("/order")

	g.JSON().GET("/list", h.ListOrders)
	g.JSON().GET("/get", h.GetOrder)
	g.JSON().GET("/item/list", h.ListItems)
	g.JSON().GET("/log/list", h.ListLogs)

	g.JSON().POST("/create", h.CreateOrder).OnSuccess(orderenums.MsgCreateSuccess)
	g.Fragment().POST("/status", h.ChangeStatus)
	g.Fragment().POST("/cancel", h.CancelOrder)
	g.SuccessFragment().POST("/refund", h.RefundOrder).OnSuccess(orderenums.OkRefunded, "订单已退款。")

	g.SuccessFragment().POST("/note", h.UpdateOrderNote).OnSuccess(orderenums.OkNoteSaved, "后台备注已保存。")

	cg := g.Group("/coupon")
	cg.JSON().GET("/get", h.GetCoupon)
	cg.JSON().GET("/validate", h.ValidateCoupon)
	cg.JSON().GET("/redemption/list", h.ListCouponRedemptions)

	cg.JSON().GET("/count-audit", h.AuditCouponCounts)
	cg.SuccessFragment().POST("/create", h.CreateCoupon).OnSuccess(orderenums.OkCouponCreated, "优惠码已创建。")
	cg.Fragment().POST("/update", h.UpdateCoupon)
	cg.Fragment().POST("/delete", h.DeleteCoupon)

	sg := g.Group("/shipment")
	sg.JSON().GET("/list", h.ListShipments)
	sg.JSON().GET("/pending", h.ListPendingShip)
	sg.JSON().GET("/form", h.ShipForm)
	sg.SuccessFragment().POST("/create", h.ShipOrder).OnSuccess(orderenums.OkShipped, "已发货，库存已按明细扣减。")

	carg := g.Group("/carrier")
	carg.JSON().GET("/list", h.ListCarriers)
	carg.SuccessFragment().POST("/create", h.CreateCarrier).OnSuccess(orderenums.OkCarrierSaved, "承运商已保存。")
	carg.SuccessFragment().POST("/update", h.UpdateCarrier).OnSuccess(orderenums.OkCarrierSaved, "承运商已保存。")

	g.JSON().GET("/currency/rate", h.GetCurrencyRate)
	g.JSON().POST("/currency/rate", h.SetCurrencyRate)

	rgp := g.Group("/return")
	rgp.JSON().GET("/list", h.ListReturns)
	rgp.JSON().GET("/get", h.GetReturn)
	rgp.Fragment().POST("/approve", h.ApproveReturn)
	rgp.Fragment().POST("/reject", h.RejectReturn)
	rgp.SuccessFragment().POST("/receive", h.ReceiveReturn).OnSuccess(orderenums.OkReturnReceived, "退货已收货，库存与退款已处理。")
}

// setupOrderPublicRoutes 挂订单访客面入口，只由 Setup 调用。
func setupOrderPublicRoutes(router *web.Router, svc ordercontract.VisitorOrderPort, middleware ...web.Middleware) {
	if router == nil || svc == nil {
		return
	}
	publicMW := make([]web.Middleware, 0, len(middleware)+1)
	publicMW = append(publicMW, web.NoStore)
	publicMW = append(publicMW, middleware...)
	publicAPI := router.Scene(orderErrScene).Group("/api/site/orders", publicMW...)
	h := &PublicHandle{svc: svc}
	read := publicAPI.JSON().Group("", mw.RequestRateLimitMiddleware(90, time.Minute), RequireVisitorOrderUser())
	read.GET("", h.VisitorList)
	read.GET("/detail", h.VisitorDetail)
	read.Fragment().GET("/ui/tools", h.VisitorTools).Fragment("site/order_tools.html")
	read.GET("/returnable", h.VisitorReturnable)
	// 原 /returns 的读取与提交共享路径额度；界面提交也在同一个桶内。
	returns := publicAPI.JSON().Group("", mw.OperationRateLimitMiddleware(90, time.Minute), RequireVisitorOrderUser())
	returns.GET("/returns", h.VisitorReturns)
	returns.POST("/returns", h.VisitorRequestReturn)
	returns.Fragment().POST("/ui/returns", h.VisitorRequestReturn)
}

func RequireVisitorOrderUser() web.Middleware {
	return func(c *web.Ctx) {
		c.NoStore()
		if actor.VisitorID(c.Context()) == 0 {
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
	Features projectcontract.FeatureReader

	GiftCards giftcardcontract.Ledger
	Platform  *platform.Platform
	Projects  interface {
		projectcontract.ProjectReader
		projectcontract.ShippingPolicyReader
	}
	// Sites 供订单列表页下拉筛选来源站点（未注入时仍支持「全部站点 / 无来源」筛选）。
	Sites projectcontract.SiteReader

	Product    productcontract.CheckoutSnapshotPort
	Inventory  inventorycontract.InventoryService
	Guest      usercontract.GuestAccountProvisioner
	Customers  orderservice.CustomerReader
	Webhooks   webhookcontract.Dispatcher
	Membership membershipcontract.Reader

	// LinkMembership 是 membership ↔ order 真环的回边，必填。
	LinkMembership membershipcontract.PurchaseSourceLink

	// Setup 阶段后台页面与访客面所需的读口与中间件。
	Products         productcontract.ProductService
	Dict             sysconfigcontract.DictReader
	Assignables      assignment.Directory `wire:"assignables"`
	StockAlerts      func(ctx context.Context, projectID string) (int, error)
	PublicMiddleware []web.Middleware `wire:"visitorWrites"`
	// FX 是汇率只读契约（基础层）；order 不再自持汇率表。
	FX fxcontract.Service

	// Mail 是订单状态通知（确认/处理中/发货/完成/取消）的发送端口。
	Mail mailcontract.MailService

	// Media 是媒体库只读端口（Excel 批量导入订单从媒体库读取已入库表格附件）。
	Media mediacontract.MediaService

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
	if d.Product == nil {
		panic("order.NewOrderModule 缺少 Product：下单校验与价格冻结必须有商品快照端口")
	}
	if d.Inventory == nil {
		panic("order.NewOrderModule 缺少 Inventory：订货模式建单必须有库存预占端口")
	}
	svc := orderservice.NewService(orderservice.ServiceDeps{Features: d.Features, Sites: d.Sites, GiftCards: d.GiftCards,
		DB:        d.Platform.DB,
		Product:   d.Product,
		Inventory: d.Inventory,
		Guest:     d.Guest,
		Customers: d.Customers, Corrections: d.Corrections,
		Webhooks:   d.Webhooks,
		Projects:   d.Projects,
		Dict:       d.Dict,
		Membership: d.Membership,
		FX:         d.FX,
		Mail:       d.Mail,
		Media:      d.Media,
	})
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
	setupOrderOpenAPI(p.OpenAPI, m.Service)
	setupDiscountOpenAPI(p.OpenAPI, m.Service)
	setupOrderPages(p.AdminPages, m.Service, m.Deps.Projects, m.Deps.Sites, m.Deps.Products,
		m.Deps.Inventory, m.Deps.Dict, m.Deps.Assignables, assignment.NewStore(p.DB), m.Deps.StockAlerts)
	setupOrderPublicRoutes(p.Router, m.Service, m.Deps.PublicMiddleware...)
	m.Service.RegisterOrderCorrections(m.Deps.Corrections)
}

// setupOrderPages 挂订单后台页面组；它只由 Setup 调用。
func setupOrderPages(pages *web.Router, svc *orderservice.Service,
	projects OrderProjectPort, sites projectcontract.SiteReader, product productcontract.ProductService,
	inventory inventorycontract.InventoryService, dict sysconfigcontract.DictReader,
	assignables assignment.Directory, store *assignment.Store,
	stockAlerts func(ctx context.Context, projectID string) (int, error)) {
	if pages == nil {
		return
	}
	pages = pages.Scene(orderErrScene)

	orderPages := NewHandle(svc, OrderPagePorts{Projects: projects, Sites: sites, Dict: dict,
		Assignments: store, Assignables: assignables})
	pages.GET("/order-taxes", mw.PageAuthz("/admin/order-taxes"), orderPages.TaxRulesPage).Page("admin/order/taxes.html")
	pages.GET("/order-taxes/edit", mw.PageAuthzAs("/admin/order-taxes/save", "POST"), mw.PageAuthz("/admin/order-taxes"), orderPages.TaxRuleForm).Fragment("admin/order/drawers/tax_rule_edit.html")
	pages.POST("/order-taxes/save", mw.CasbinMiddlewareForPath("/admin/order-taxes/save"), orderPages.SaveTaxRule)
	pages.POST("/order-taxes/delete", mw.CasbinMiddlewareForPath("/admin/order-taxes/delete"), orderPages.DeleteTaxRule)
	pages.GET("/coupons/batches", mw.PageAuthz("/admin/coupons/batches"), orderPages.CouponBatchesPage).Page("admin/order/coupon_batches.html")
	pages.POST("/coupons/batches/create", mw.CasbinMiddlewareForPath("/admin/coupons/batches/create"), orderPages.CreateCouponBatch).Fragment("admin/order/components/coupon_batch_detail.html")
	pages.GET("/coupons/batches/detail", mw.PageAuthz("/admin/coupons/batches"), orderPages.CouponBatchDetail).Fragment("admin/order/components/coupon_batch_detail.html")
	pages.GET("/coupons/batches/export", web.PrivateNoStore, mw.PageAuthz("/admin/coupons/batches/export"), orderPages.ExportCouponBatch)
	pages.GET("/orders",
		mw.PageAuthz("/admin/orders"),
		orderPages.OrdersPage).Name("admin.order.index")
	pages.GET("/orders/export",
		web.NoStore,
		mw.PageAuthz("/api/order/export"),
		orderPages.OrdersExport).Name("admin.order.export")
	pages.GET("/my/orders",
		mw.PageAuthz("/admin/my/orders"),
		orderPages.MyOrdersPage).Name("admin.order.mine")
	pages.GET("/orders/detail",
		allowOrderDetailPage,
		orderPages.OrderDetailPage).Name("admin.order.detail")
	pages.GET("/orders/profit", mw.PageAuthz("/admin/orders/profit"), orderPages.OrderProfitFragment).Fragment().Name("admin.order.profit")
	pages.GET("/orders/assign-form",
		mw.CasbinMiddlewareForPathAs("/admin/orders/assign", http.MethodPost),
		orderPages.OrderAssignForm).Fragment().Name("admin.order.assignForm")
	pages.POST("/orders/assign",
		mw.CasbinMiddlewareForPath("/admin/orders/assign"),
		orderPages.OrderAssignSave).Name("admin.order.assign")
	setupOrderWorkbenchPages(pages, NewWorkbenchHandle(svc, projects))
	pages.GET("/orders/pay-form", mw.PageAuthzAs("/api/order/status", http.MethodPost), orderPages.quickOrderAction("pay")).Fragment().Name("admin.order.payForm")
	pages.GET("/orders/cancel-form", mw.PageAuthzAs("/api/order/cancel", http.MethodPost), orderPages.quickOrderAction("cancel")).Fragment().Name("admin.order.cancelForm")
	pages.GET("/orders/address-form", mw.PageAuthzAs("/admin/orders/shipping-address", http.MethodPost), orderPages.quickOrderAction("address")).Fragment().Name("admin.order.addressForm")
	pages.GET("/orders/note-form", mw.PageAuthzAs("/api/order/note", http.MethodPost), orderPages.quickOrderAction("note")).Fragment().Name("admin.order.noteForm")

	fulfil := &orderFulfilHandle{svc: svc}
	pages.POST("/orders/dispatch", mw.CasbinMiddlewareForPath("/api/order/update"), fulfil.DispatchPackages).Name("admin.order.dispatch")
	pages.POST("/orders/replace-item/custom", mw.CasbinMiddlewareForPath("/api/order/update"), mw.CasbinMiddlewareForPath("/admin/orders/replace-item/custom"), fulfil.ReplaceOrderItemCustom)
	pages.POST("/orders/replace-item", mw.CasbinMiddlewareForPath("/api/order/update"), fulfil.ReplaceOrderItem).Name("admin.order.replaceItem")
	pages.POST("/orders/finish", mw.CasbinMiddlewareForPath("/api/order/update"), fulfil.FinishOrder).Name("admin.order.finish")
	pages.POST("/orders/post-adjustment", mw.CasbinMiddlewareForPath("/admin/orders/post-adjustment"), fulfil.CreatePostAdjustment).Name("admin.order.postAdjustment")
	pages.GET("/orders/finish-form", mw.PageAuthzAs("/api/order/update", http.MethodPost), orderPages.OrderFulfilForm).Fragment().Name("admin.order.finishForm")
	pages.GET("/orders/dispatch-form", mw.PageAuthzAs("/api/order/update", http.MethodPost), orderPages.OrderDispatchForm).Fragment().Name("admin.order.dispatchForm")
	pages.GET("/orders/post-adjustment-form", mw.PageAuthzAs("/admin/orders/post-adjustment", http.MethodPost), orderPages.OrderFulfilForm).Fragment().Name("admin.order.postAdjustmentForm")
	pages.GET("/orders/reserve-form", mw.PageAuthzAs("/api/order/update", http.MethodPost), orderPages.OrderReserveDrawer).Fragment().Name("admin.order.reserveForm")
	pages.POST("/orders/retry-reserve", mw.CasbinMiddlewareForPath("/api/order/update"), orderPages.RetryOrderReserve).Name("admin.order.retryReserve")

	// 共享异步选品器（凭证换品 / 改单新增商品 / 售后补发换品共用）
	variantLookup := NewOrderVariantLookupHandle(svc)
	pages.JSON().GET("/orders/variant-lookup", AllowOrderVariantLookup, variantLookup.OrderVariantLookup).Name("admin.order.variantLookup")

	// 待发货 / 部分发货订单商品明细编辑（改量 / 删未出库行 / 新增商品）
	itemsAdjust := NewOrderItemsAdjustHandle(svc)
	pages.GET("/orders/items-adjust-form", mw.PageAuthzAs("/api/order/update", http.MethodPost), itemsAdjust.OrderItemsAdjustForm).Fragment().Name("admin.order.itemsAdjustForm")
	pages.POST("/orders/items/adjust/custom", mw.CasbinMiddlewareForPath("/api/order/update"), mw.CasbinMiddlewareForPath("/admin/orders/items/adjust/custom"), itemsAdjust.AdjustOrderItemsCustom)
	pages.POST("/orders/items-adjust", mw.CasbinMiddlewareForPath("/api/order/update"), itemsAdjust.AdjustOrderItems).Name("admin.order.itemsAdjust")

	// 显式成本调整与已发包发货冲销
	costAdj := NewOrderCostAdjustHandle(svc)
	pages.GET("/orders/cost-adjust-form", mw.PageAuthzAs("/api/order/update", http.MethodPost), costAdj.OrderCostAdjustForm).Fragment().Name("admin.order.costAdjustForm")
	pages.GET("/orders/cost-adjustments", mw.PageAuthz("/admin/orders"), costAdj.OrderCostAdjustHistory).Fragment().Name("admin.order.costAdjustments")
	pages.POST("/orders/cost-adjust", mw.CasbinMiddlewareForPath("/api/order/update"), costAdj.CreateOrderCostAdjustment).Name("admin.order.costAdjust")
	pages.POST("/orders/outbound-reverse", mw.CasbinMiddlewareForPath("/api/order/update"), costAdj.ReverseOrderOutbound).Name("admin.order.outboundReverse")
	pages.GET("/orders/replace-form", mw.PageAuthzAs("/api/order/update", http.MethodPost), orderPages.OrderFulfilForm).Fragment().Name("admin.order.replaceForm")

	// 订单概览（阶段 E 报表替换旧销售概览，不做双轨）：/admin/orders/overview 只此一处。
	ePages := NewHandle(svc, OrderPagePorts{Projects: projects, Settings: svc})
	pages.GET("/orders/overview", mw.PageAuthz("/admin/orders/overview"), ePages.OrderOverviewPage).Name("admin.order.overview")
	pages.GET("/orders/overview/waterfall", mw.PageAuthz("/admin/orders/overview"), ePages.OrderOverviewWaterfallFragment).Fragment().Name("admin.order.overviewWaterfall")
	pages.GET("/orders/overview/risk", mw.PageAuthz("/admin/orders/overview"), ePages.OrderOverviewRiskFragment).Fragment().Name("admin.order.overviewRisk")
	pages.GET("/orders/overview/slow", mw.PageAuthz("/admin/orders/overview"), ePages.OrderOverviewSlowFragment).Fragment().Name("admin.order.overviewSlow")
	pages.GET("/orders/settings", mw.PageAuthz("/admin/orders/settings"), ePages.OrderSettingsPage).Name("admin.order.settings")
	pages.POST("/orders/settings/save", mw.CasbinMiddlewareForPath("/api/order/update"), ePages.OrderSettingsSave).Name("admin.order.settingsSave")
	pages.POST("/orders/settings/notify/save", mw.CasbinMiddlewareForPath("/admin/orders/settings/notify/save"), ePages.OrderNotifySettingsSave).Name("admin.order.settingsNotifySave")
	pages.GET("/discounts", mw.PageAuthz("/admin/discounts"), ePages.DiscountRulesPage).Name("admin.order.discounts")
	pages.GET("/discounts/drawer", mw.PageAuthzAs("/admin/discounts/save", http.MethodPost), mw.PageAuthz("/admin/discounts"), ePages.DiscountRuleDrawer).Fragment().Name("admin.order.discountsDrawer")
	pages.POST("/discounts/save", mw.CasbinMiddlewareForPath("/admin/discounts/save"), ePages.DiscountRuleSave).Name("admin.order.discountsSave")
	pages.POST("/discounts/delete", mw.CasbinMiddlewareForPath("/admin/discounts/delete"), ePages.DiscountRuleDelete).Name("admin.order.discountsDelete")
	pages.GET("/products/overview", mw.PageAuthz("/admin/products/overview"), ePages.ProductOverview).Name("admin.order.productsOverview")
	pages.GET("/products/overview/split", mw.PageAuthz("/admin/products/overview"), ePages.ProductOverview).Fragment().Name("admin.order.productsOverviewSplit")

	avail, _ := product.(productcontract.VariantAvailabilityLookupPort)
	orderCreate := NewHandle(svc, OrderPagePorts{Projects: projects, Catalog: product, Availability: avail, Dict: dict})
	pages.Page().GET("/orders/new",
		mw.PageAuthzAs("/api/order/create", http.MethodPost),
		orderCreate.OrderCreatePage).Name("admin.order.new")

	pages.Fragment().POST("/orders/create",
		mw.CasbinMiddlewareForPath("/api/order/create"),
		orderCreate.OrderCreateSubmit).Name("admin.order.create")

	orderImport := &orderImportHandle{svc: svc, projects: projects, catalog: product}
	pages.GET("/orders/import/new",
		mw.PageAuthzAs("/api/order/create", http.MethodPost),
		orderImport.OrderImportForm).Fragment().Name("admin.order.importNew")
	pages.Stream().GET("/orders/import/template",
		web.NoStore,
		mw.PageAuthzAs("/api/order/create", http.MethodPost),
		orderImport.OrderImportTemplate).Name("admin.order.importTemplate")
	pages.GET("/orders/import/preview",
		mw.PageAuthzAs("/api/order/create", http.MethodPost),
		orderImport.OrderImportPreview).Fragment().Name("admin.order.importPreview")
	pages.POST("/orders/import/commit",
		mw.CasbinMiddlewareForPath("/api/order/create"),
		orderImport.OrderImportCommit).Fragment().Name("admin.order.importCommit")

	returnPages := NewHandle(svc, OrderPagePorts{Projects: projects, Inventory: inventory, Dict: dict})
	pages.GET("/returns/detail",
		mw.PageAuthz("/admin/returns"),
		returnPages.ReturnDetailPage).Name("admin.order.returnDetail")
	pages.GET("/returns/action",
		mw.PageAuthz("/api/order/return/list"),
		returnPages.ReturnActionPage).Name("admin.order.returnAction")

	shipPages := NewHandle(svc, OrderPagePorts{Projects: projects})

	pages.POST("/orders/tracking/preview", mw.CasbinMiddlewareForPath("/api/order/shipment/create"),
		mw.CasbinMiddlewareForPathAs("/admin/orders", http.MethodGet), shipPages.TrackingPreview).Fragment("admin/order/components/tracking_batch.html").Name("admin.order.trackingPreview")
	pages.POST("/orders/tracking/apply", mw.CasbinMiddlewareForPath("/api/order/shipment/create"),
		mw.CasbinMiddlewareForPathAs("/admin/orders", http.MethodGet), shipPages.TrackingApply).Fragment("admin/order/components/tracking_batch.html").Name("admin.order.trackingApply")

	pages.Fragment().GET("/orders/ship-form", mw.CasbinMiddlewareForPathAs("/api/order/shipment/create", http.MethodPost),
		shipPages.ShipFormFragment).Name("admin.order.shipForm")

	pages.GET("/order-carriers", mw.PageAuthz("/api/order/carrier/list"),
		shipPages.OrderCarriersPage).Name("admin.order.carriers")

	pages.GET("/order-carriers/new", mw.PageAuthzAs("/api/order/carrier/create", http.MethodPost),
		shipPages.OrderCarrierNewDrawer).Fragment().Name("admin.order.carriersNew")

	pages.GET("/order-carriers/form", mw.PageAuthzAs("/api/order/carrier/update", http.MethodPost),
		shipPages.OrderCarrierEditDrawer).Fragment().Name("admin.order.carriersEdit")

	pages.POST("/order-carriers/create", mw.CasbinMiddlewareForPath("/api/order/carrier/create"),
		shipPages.OrderCarrierCreatePage).Name("admin.order.carriersCreate")

	pages.POST("/order-carriers/update", mw.CasbinMiddlewareForPath("/api/order/carrier/update"),
		shipPages.OrderCarrierUpdatePage).Name("admin.order.carriersUpdate")

	// 删除复用 carrier/update 的权限码（同属承运商维护）：没有历史发货单引用才允许删。
	pages.POST("/order-carriers/delete", mw.CasbinMiddlewareForPath("/api/order/carrier/update"),
		shipPages.OrderCarrierDeletePage).Name("admin.order.carriersDelete")
	pages.SuccessFragment().POST("/order-carriers/bulk-status", mw.CasbinMiddlewareForPath("/api/order/carrier/update"),
		shipPages.OrderCarriersBulkStatus).OnSuccess(orderenums.OkCarrierSaved, "承运商已保存。").Name("admin.order.carriersBulkStatus")
	pages.POST("/order-carriers/bulk-delete", mw.CasbinMiddlewareForPath("/api/order/carrier/update"),
		shipPages.OrderCarriersBulkDelete).Name("admin.order.carriersBulkDelete")

	couponPages := NewHandle(svc, OrderPagePorts{CouponProjects: projects, Coupons: svc,
		Assignments: store, Assignables: assignables})
	pages.GET("/my/coupons",
		mw.PageAuthz("/admin/my/coupons"),
		couponPages.MyCouponsPage).Name("admin.order.myCoupons")
	pages.GET("/coupons",
		mw.RouteAuthz(),
		couponPages.CouponsPage).Name("admin.order.coupons")
	pages.GET("/coupons/detail",
		mw.PageAuthz("/admin/coupons"),
		couponPages.CouponDetailPage).Name("admin.order.couponDetail")
	pages.GET("/coupons/assign-form",
		mw.CasbinMiddlewareForPathAs("/admin/coupons/assign", http.MethodPost),
		couponPages.CouponAssignForm).Fragment().Name("admin.order.couponAssignForm")
	pages.POST("/coupons/assign",
		mw.CasbinMiddlewareForPath("/admin/coupons/assign"),
		couponPages.CouponAssignSave).Name("admin.order.couponAssign")

	couponForms := pages.Group("", web.NoStore)
	couponForms.GET("/coupons/new",
		mw.PageAuthzAs("/api/order/coupon/create", http.MethodPost),
		couponPages.CouponNewDrawer).Fragment().Name("admin.order.couponNew")
	couponForms.GET("/coupons/form",
		mw.PageAuthzAs("/api/order/coupon/update", http.MethodPost),
		couponPages.CouponEditDrawer).Fragment().Name("admin.order.couponEdit")
}

// Tasks 交出 order 的后台循环。
func (m *OrderModule) Tasks() []lifecycle.BackgroundTask {
	return m.tasks
}

func setupOrderOpenAPI(api *web.Router, svc ordercontract.OrderService) {
	if api == nil || svc == nil {
		return
	}
	h := &orderOpenAPIHandle{svc: svc}
	og := api.Group("/orders")
	og.GET("", h.ListOrders).OpenAPI(web.APIMeta{Domain: "orders", ActingAs: []web.APITarget{{Path: "/admin/orders", Method: "GET"}}, Summary: "按工程与条件分页列出订单", Query: orderdto.ListOrderReq{}})
	og.GET("/metrics/daily", h.DailySeries).OpenAPI(web.APIMeta{Domain: "orders", ActingAsOnly: true, ActingAs: []web.APITarget{{Path: "/admin/orders", Method: "GET"}}, Summary: "按 UTC 日期汇总订单数、已成交订单数和净销售额（分）", Query: orderdto.OrderDailySeriesReq{}})
	og.GET("/{id}", h.GetOrder).OpenAPI(web.APIMeta{Domain: "orders", ActingAs: []web.APITarget{{Path: "/api/order/get", Method: "GET"}}, Summary: "读取订单详情、明细与状态日志", Query: orderdto.OpenAPIOrderProjectQuery{}})
	og.POST("/{id}/ship", h.ShipOrder).OpenAPI(web.APIMeta{Domain: "orders", ActingAs: []web.APITarget{{Path: "/api/order/shipment/create", Method: "POST"}}, Summary: "订单分包发货（支持 ?dryRun=true）", Req: orderdto.OpenAPIShipOrderReq{}, SupportsDryRun: true, RequiresIdem: true})
	og.POST("/{id}/cancel", h.CancelOrder).OpenAPI(web.APIMeta{Domain: "orders", ActingAs: []web.APITarget{{Path: "/api/order/cancel", Method: "POST"}}, Summary: "取消订单（支持 ?dryRun=true）", Req: orderdto.OpenAPICancelOrderReq{}, SupportsDryRun: true, RequiresIdem: true})
	og.POST("/{id}/refund", h.RefundOrder).OpenAPI(web.APIMeta{Domain: "orders", ActingAs: []web.APITarget{{Path: "/api/order/refund", Method: "POST"}}, Summary: "订单退款（支持 ?dryRun=true）", Req: orderdto.OpenAPIRefundOrderReq{}, SupportsDryRun: true, RequiresIdem: true})

	ag := api.Group("/aftersales")
	ag.GET("", h.ListAftersales).OpenAPI(web.APIMeta{Domain: "orders", ActingAs: []web.APITarget{{Path: "/api/order/return/list", Method: "GET"}}, Summary: "列出售后/退货申请单", Query: orderdto.ReturnListReq{}})
	ag.POST("/{id}/resolve", h.ResolveAftersale).OpenAPI(web.APIMeta{Domain: "orders", ActingAs: []web.APITarget{{Path: "/api/order/return/approve", Method: "POST"}, {Path: "/api/order/return/reject", Method: "POST"}}, Summary: "同意或拒绝售后申请（支持 ?dryRun=true）", Req: orderdto.OpenAPIAftersaleResolveReq{}, SupportsDryRun: true, RequiresIdem: true})
}

func setupOrderWorkbenchPages(pages *web.Router, h *WorkbenchHandle) {
	pages.GET("/orders/pending", mw.PageAuthz("/admin/orders/pending"), h.PendingWorkbench).Name("admin.order.pending")
	pages.GET("/orders/completed", mw.PageAuthz("/admin/orders/completed"), h.CompletedWorkbench).Name("admin.order.completed")
	pages.POST("/orders/shipping-address", mw.CasbinMiddlewareForPath("/admin/orders/shipping-address"), h.SaveShippingAddress).Name("admin.order.shippingAddress")
	pages.POST("/orders/bulk-finish", mw.CasbinMiddlewareForPath("/admin/orders/bulk-finish"), h.BulkFinish).Fragment().Name("admin.order.bulkFinish")
	pages.GET("/returns", mw.PageAuthz("/admin/returns"), h.AftersaleWorkbench).Name("admin.order.returns")
	pages.JSON().GET("/returns/order-lookup", mw.CasbinMiddlewareForPath("/admin/returns/order-lookup"), h.WorkbenchOrderLookup).Name("admin.order.returnOrderLookup")
	pages.GET("/returns/new", mw.PageAuthz("/admin/returns/new"), h.AftersaleDrawer).Fragment().Name("admin.order.returnNew")
	pages.POST("/returns/create/custom", mw.CasbinMiddlewareForPath("/admin/returns/create"), mw.CasbinMiddlewareForPath("/admin/returns/create/custom"), h.CreateAftersaleCustom)
	pages.POST("/returns/create", mw.CasbinMiddlewareForPath("/admin/returns/create"), h.CreateAftersale).Name("admin.order.returnCreate")
	pages.POST("/returns/refund", mw.CasbinMiddlewareForPath("/admin/returns/refund"), h.ConfirmAftersaleRefund).Name("admin.order.returnRefund")
	pages.POST("/returns/cancel", mw.CasbinMiddlewareForPath("/admin/returns/cancel"), h.CancelAftersale).Name("admin.order.returnCancel")
}

// LinkRefund 接入支付模块的原路退款端口。
func (m *OrderModule) LinkRefund(port ordercontract.RefundPort) { m.Service.LinkRefund(port) }

func setupDiscountOpenAPI(api *web.Router, svc *orderservice.Service) {
	if api == nil || svc == nil {
		return
	}
	h := &discountOpenAPIHandle{svc: svc}
	g := api.Group("/discounts")
	read := web.APITarget{Path: "/admin/discounts", Method: "GET"}
	save := web.APITarget{Path: "/admin/discounts/save", Method: "POST"}
	g.GET("", h.ListDiscountRules).OpenAPI(web.APIMeta{Domain: "discounts", ActingAsOnly: true, ActingAs: []web.APITarget{read}, Summary: "查询工程折扣条件、动作与启用状态（enabled=false 或 Status=0 为停用，true 或 1 为启用）", Query: orderdto.DiscountListQuery{}})
	g.POST("/drafts", h.DiscountDraft).OpenAPI(web.APIMeta{Domain: "discounts", ActingAsOnly: true, ActingAs: []web.APITarget{save}, Summary: "新建停用的百分比折扣，percentOff 为减免百分比（九折填 10），firstOrder 表示仅限首单", Req: orderdto.DiscountDraftReq{}, SupportsDryRun: true, RequiresIdem: true})
	g.POST("/drafts/rename", h.RenameDiscountDraft).OpenAPI(web.APIMeta{Domain: "discounts", ActingAsOnly: true, ActingAs: []web.APITarget{read, save}, Summary: "按原名和 ID 重命名停用的折扣规则，不改变优惠内容", Req: orderdto.DiscountRenameReq{}, SupportsDryRun: true, RequiresIdem: true})
}
