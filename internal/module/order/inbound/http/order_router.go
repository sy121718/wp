package orderhttp

import (
	"context"
	"errors"

	"go_wp/internal/middleware/builtin"
	aicontract "go_wp/internal/module/ai/contract"
	inventorycontract "go_wp/internal/module/inventory/contract"
	orderstock "go_wp/internal/module/inventory/outbound/orderstock"
	membershipcontract "go_wp/internal/module/membership/contract"
	userenums "go_wp/internal/module/user/enums"
	"go_wp/pkg/response"
	"time"

	"github.com/gin-gonic/gin"

	ordercontract "go_wp/internal/module/order/contract"
	ordermcp "go_wp/internal/module/order/inbound/mcp"
	ordermodel "go_wp/internal/module/order/model"
	"go_wp/internal/module/order/outbound/currencydict"
	orderservice "go_wp/internal/module/order/service"
	productcontract "go_wp/internal/module/product/contract"
	projectcontract "go_wp/internal/module/project/contract"
	sysconfigcontract "go_wp/internal/module/sysconfig/contract"
	usercontract "go_wp/internal/module/user/contract"
	userhttp "go_wp/internal/module/user/inbound/http"
	webhookcontract "go_wp/internal/module/webhook/contract"

	"go_wp/pkg/lifecycle"
	"go_wp/pkg/mcp"
	mw "go_wp/pkg/middleware"
	pageview "go_wp/pkg/view"
	"go_wp/pkg/wiring"
)

func init() {
	wiring.Register[ordercontract.OrderService](ordercontract.CapOrderService, SetupOrderRoutes)
}

// SetupOrderRoutes 是订单模块唯一入口：用商品、库存操作面、访客账号补齐、事件派发四份
// 契约构造服务，挂后台 API / 页面组与访客面，注册订单各类工具。
//
// 商品、库存侧 StockOperator、用户、webhook、系统配置都是构造型依赖（取用时容器就地
// 构造）；仓库解析、发货库存探针、销售页库存告警与会员身份会反向取用本模块，延迟到
// Resolve 阶段接线。
func SetupOrderRoutes(caps *wiring.Caps) ordercontract.OrderService {
	db := wiring.DB(caps)
	projects := wiring.Must[projectcontract.ProjectService](caps, projectcontract.CapProjectService)
	product := wiring.Must[productcontract.ProductService](caps, productcontract.CapProductService)
	stock := wiring.Must[*orderstock.Operator](caps, inventorycontract.CapStockOperator)
	inventory := wiring.Must[inventorycontract.InventoryService](caps, inventorycontract.CapInventoryService)
	guest := wiring.Must[usercontract.UserService](caps, usercontract.CapUserService)
	webhooks := wiring.Must[webhookcontract.Dispatcher](caps, webhookcontract.CapDispatcher)
	dict := wiring.Must[sysconfigcontract.DictReader](caps, wiring.KeySysConfigDict)

	svc := orderservice.NewService(
		ordermodel.NewOrderModel(db),
		ordermodel.NewOrderItemModel(db),
		ordermodel.NewOrderStatusLogModel(db),

		ordermodel.NewCouponModel(db),

		ordermodel.NewReturnModel(db),
		product,
		stock,
		guest,
		webhooks,
	)

	svc.SetProjects(projects)

	svc.SetShipmentModels(ordermodel.NewOrderShipmentModel(db), ordermodel.NewOrderCarrierModel(db))

	if warehouses := orderstock.NewWarehouseSource(inventory); warehouses != nil {
		svc.SetWarehouseSource(warehouses)
	}

	if dict != nil {
		svc.SetCurrencyLister(currencydict.New(dict))
	}
	h := NewHandle(svc)

	g := wiring.AuthorizedAPI(caps).Group("/order")

	g.GET("/list", h.ListOrders)
	g.GET("/get", h.GetOrder)
	g.GET("/item/list", h.ListItems)
	g.GET("/log/list", h.ListLogs)

	g.POST("/create", pageview.HTMLFragment, h.CreateOrder)
	g.POST("/status", pageview.HTMLFragment, h.ChangeStatus)
	g.POST("/cancel", pageview.HTMLFragment, h.CancelOrder)
	g.POST("/refund", pageview.HTMLFragment, h.RefundOrder)

	g.POST("/note", pageview.HTMLFragment, h.UpdateOrderNote)

	cg := g.Group("/order/coupon")
	cg.GET("/list", h.ListCoupons)
	cg.GET("/get", h.GetCoupon)
	cg.GET("/validate", h.ValidateCoupon)
	cg.GET("/redemption/list", h.ListCouponRedemptions)

	cg.GET("/count-audit", h.AuditCouponCounts)
	cg.POST("/create", pageview.HTMLFragment, h.CreateCoupon)
	cg.POST("/update", pageview.HTMLFragment, h.UpdateCoupon)
	cg.POST("/delete", pageview.HTMLFragment, h.DeleteCoupon)

	sg := g.Group("/order/shipment")
	sg.GET("/list", h.ListShipments)
	sg.GET("/pending", h.ListPendingShip)
	sg.GET("/form", h.ShipForm)
	sg.POST("/create", pageview.HTMLFragment, h.ShipOrder)

	carg := g.Group("/order/carrier")
	carg.GET("/list", h.ListCarriers)
	carg.POST("/create", pageview.HTMLFragment, h.CreateCarrier)
	carg.POST("/update", pageview.HTMLFragment, h.UpdateCarrier)

	g.GET("/order/currency/rate", h.GetCurrencyRate)
	g.POST("/order/currency/rate", pageview.HTMLFragment, h.SetCurrencyRate)

	rgp := g.Group("/order/return")
	rgp.GET("/list", h.ListReturns)
	rgp.GET("/get", h.GetReturn)
	rgp.POST("/approve", pageview.HTMLFragment, h.ApproveReturn)
	rgp.POST("/reject", pageview.HTMLFragment, h.RejectReturn)
	rgp.POST("/receive", pageview.HTMLFragment, h.ReceiveReturn)

	SetupOrderPages(wiring.RouteRegistry(caps), wiring.AdminPages(caps), svc, projects, product,
		orderstock.NewWarehouseSource(inventory), dict)

	caps.AddTasks(lifecycle.BackgroundTask{Name: "order.pending_expiry", Start: func(ctx context.Context) func() {
		return orderservice.StartPendingOrderExpiryScheduler(ctx, svc)
	}})

	var orderSvc ordercontract.OrderService = svc
	concrete, ok := orderSvc.(*orderservice.Service)
	if !ok {
		panic("订单模块装配返回的不是具体 service（退货仓库 / 库存行 / 会员等注入点无法接线）")
	}
	// 库存行定位：改库存时按（变体, 仓库）定位库存行，与下单占用同一份操作面。
	concrete.SetStockRowLocator(stock)

	wireOrderStockPorts(caps, concrete)
	wireOrderMembership(caps, concrete)
	mountPublicOrderRoutes(caps, orderSvc, guest)
	registerOrderTools(caps, orderSvc)

	caps.Provide(ordercontract.CapOrderService, orderSvc)
	return orderSvc
}

func SetupOrderPublicRoutes(reg *mw.Registry, router *gin.Engine, svc ordercontract.VisitorOrderPort, middleware ...gin.HandlerFunc) {
	if router == nil || svc == nil {
		return
	}
	publicAPI := mw.NewRouteGroupIn(reg, router.Group("/api/site/orders", middleware...))
	publicAPI.Use(builtin.RequestRateLimitMiddleware(90, time.Minute), requireVisitorOrderUser())
	h := &PublicHandle{svc: svc}
	publicAPI.GET("", h.VisitorList)
	publicAPI.GET("/detail", h.VisitorDetail)
	publicAPI.GET("/returnable", h.VisitorReturnable)
	publicAPI.GET("/returns", h.VisitorReturns)
	publicAPI.POST("/returns", h.VisitorRequestReturn)
}
func requireVisitorOrderUser() gin.HandlerFunc {
	return func(c *gin.Context) {
		c.Header("Cache-Control", "no-store")
		if visitorOrderUserID(c) == 0 {
			response.ErrorStatusAuto(c, "user", userenums.Err(userenums.ErrNotLoggedIn))
			c.Abort()
			return
		}
		c.Next()
	}
}

// wireOrderStockPorts 延迟接线库存侧端口：仓库解析（必需）、发货探针与销售页告警（可选）。
func wireOrderStockPorts(caps *wiring.Caps, svc *orderservice.Service) {
	// 仓库解析：退货 / 换货按仓库维度回写库存（必需）。
	wiring.Require[inventorycontract.ProductStockLookup](caps, inventorycontract.CapInventoryService,
		"退货与换货需要按仓库解析库存行", func(lookup inventorycontract.ProductStockLookup) error {
			svc.SetWarehouseResolver(orderstock.NewWarehouseResolver(lookup))
			return nil
		})

	// 发货库存探针：发货前核对仓库维度库存（可选）。
	wiring.Opt[productcontract.VariantWarehouseStockPort](caps, productcontract.CapProductService,
		"发货前核对仓库维度库存", func(refs productcontract.VariantWarehouseStockPort) error {
			lookup, ok := wiring.Try[inventorycontract.ProductStockLookup](caps, inventorycontract.CapInventoryService)
			if !ok {
				return errors.New("缺少库存只读端口（ProductStockLookup）：发货库存探针无法装配")
			}
			svc.SetShipStockProbe(orderstock.NewShipProbe(lookup, refs))
			return nil
		})

	// 销售页库存告警：低库存商品数由库存模块算（可选）。
	wiring.Opt[inventorycontract.StockAlertReader](caps, inventorycontract.CapInventoryService,
		"销售页的库存告警数", func(alerts inventorycontract.StockAlertReader) error {
			SetSalesStockAlerts(func(ctx context.Context, projectID string) (int, error) {
				got, err := alerts.StockAlert(ctx, projectID)
				if err != nil || got == nil {
					return 0, err
				}
				return int(got.Alert), nil
			})
			return nil
		})
}

// wireOrderMembership 延迟接线会员身份：等级折扣与权益（可选，缺了按非会员计价）。
func wireOrderMembership(caps *wiring.Caps, svc *orderservice.Service) {
	wiring.Opt[membershipcontract.Reader](caps, membershipcontract.CapMembershipService,
		"订单会员折扣与权益", func(reader membershipcontract.Reader) error {
			svc.SetMembershipReader(reader)
			return nil
		})
}

// mountPublicOrderRoutes 访客面：下单、查询、支付回跳都走访客会话与 CSRF，不要求登录。
func mountPublicOrderRoutes(caps *wiring.Caps, svc ordercontract.OrderService, users usercontract.UserService) {
	SetupOrderPublicRoutes(wiring.RouteRegistry(caps), wiring.Router(caps), svc,
		userhttp.VisitorIdentityMiddleware(users), userhttp.VisitorCSRFMiddleware())
}

// registerOrderTools 注册订单工具：查询 / 概览 / 写 / 状态 / 优惠券 / 退货。
func registerOrderTools(caps *wiring.Caps, svc ordercontract.OrderService) {
	store := wiring.Must[mcp.IdempotencyStore](caps, aicontract.CapIdempotencyStore)
	if orderTools, err := ordermcp.Tools(svc); err != nil {
		panic("订单模块工具装配失败：" + err.Error())
	} else if err := wiring.Tools(caps).RegisterAll(orderTools...); err != nil {
		panic("订单工具注册失败：" + err.Error())
	}

	if overviewTools, err := ordermcp.OverviewTools(svc); err != nil {
		panic("订单概览工具装配失败：" + err.Error())
	} else if err := wiring.Tools(caps).RegisterAll(overviewTools...); err != nil {
		panic("订单概览工具注册失败：" + err.Error())
	}

	orderWriter, ok := svc.(ordercontract.OrderWriter)
	if !ok {
		panic("订单模块未实现写工具所需的 CreateAdminOrder，装配缺陷")
	}
	if orderWriteTools, err := ordermcp.WriteTools(orderWriter, store); err != nil {
		panic("订单写工具装配失败：" + err.Error())
	} else if err := wiring.Tools(caps).RegisterAll(orderWriteTools...); err != nil {
		panic("订单写工具注册失败：" + err.Error())
	}

	if orderStatusTools, err := ordermcp.StatusWriteTools(svc); err != nil {
		panic("订单状态工具装配失败：" + err.Error())
	} else if err := wiring.Tools(caps).RegisterAll(orderStatusTools...); err != nil {
		panic("订单状态工具注册失败：" + err.Error())
	}

	if couponTools, err := ordermcp.CouponTools(svc, svc, store); err != nil {
		panic("优惠券工具装配失败：" + err.Error())
	} else if err := wiring.Tools(caps).RegisterAll(couponTools...); err != nil {
		panic("优惠券工具注册失败：" + err.Error())
	}
	if returnTools, err := ordermcp.ReturnTools(svc, svc, store); err != nil {
		panic("退货工具装配失败：" + err.Error())
	} else if err := wiring.Tools(caps).RegisterAll(returnTools...); err != nil {
		panic("退货工具注册失败：" + err.Error())
	}
	if queryTools, err := ordermcp.QueryTools(svc); err != nil {
		panic("订单查询工具装配失败：" + err.Error())
	} else if err := wiring.Tools(caps).RegisterAll(queryTools...); err != nil {
		panic("订单查询工具注册失败：" + err.Error())
	}
}
