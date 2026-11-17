package orderhttp

import (
	"context"
	"time"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	"go_wp/internal/middleware/builtin"
	membershipcontract "go_wp/internal/module/membership/contract"
	ordercontract "go_wp/internal/module/order/contract"
	ordermcp "go_wp/internal/module/order/inbound/mcp"
	orderservice "go_wp/internal/module/order/service"
	productcontract "go_wp/internal/module/product/contract"
	projectcontract "go_wp/internal/module/project/contract"
	sysconfigcontract "go_wp/internal/module/sysconfig/contract"
	usercontract "go_wp/internal/module/user/contract"
	userenums "go_wp/internal/module/user/enums"
	webhookcontract "go_wp/internal/module/webhook/contract"
	"go_wp/pkg/lifecycle"
	"go_wp/pkg/mcp"
	mw "go_wp/pkg/middleware"
	"go_wp/pkg/platform"
	"go_wp/pkg/response"
	pageview "go_wp/pkg/view"
)

// SetupOrderRoutes 挂订单后台 API：服务由应用启动层构造，全部端口都在构造函数里给齐。
// 页面组、访客面、工具面与后台循环分别由 SetupOrderPages / SetupOrderPublicRoutes /
// RegisterOrderTools / OrderBackgroundTasks 显式装配。
func SetupOrderRoutes(api *mw.RouteGroup, svc ordercontract.OrderService) {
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

// OrderBackgroundTasks 交出订单的后台循环（待支付超时关闭）。
func OrderBackgroundTasks(svc *orderservice.Service) []lifecycle.BackgroundTask {
	return []lifecycle.BackgroundTask{{
		Name: "order.pending_expiry",
		Start: func(ctx context.Context) func() {
			return orderservice.StartPendingOrderExpiryScheduler(ctx, svc)
		},
	}}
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

// OrderConfig 是 order 模块构造自身所需的依赖。
type OrderConfig struct {
	DB *gorm.DB

	Product         productcontract.VariantSnapshotPort
	Stock           ordercontract.StockOperator
	StockRows       ordercontract.StockRowLocator
	Guest           usercontract.GuestAccountProvisioner
	Webhooks        webhookcontract.Dispatcher
	Projects        projectcontract.ProjectService
	Warehouses      ordercontract.WarehouseResolver
	WarehouseSource ordercontract.ReturnWarehouseSource
	StockProbe      ordercontract.ShipStockProbe
	Currencies      ordercontract.CurrencyLister
	Membership      membershipcontract.Reader

	// LinkMembership 是 membership ↔ order 真环的回边，必填。
	LinkMembership membershipcontract.PurchaseSourceLink
}

// OrderModule 是 order 模块的装配结果：Service 供其他模块共享。
type OrderModule struct {
	Service *orderservice.Service

	tasks []lifecycle.BackgroundTask
}

// NewOrderModule 构造 order 服务，并在构造完成后回接 membership 的消费额来源。
func NewOrderModule(c OrderConfig) *OrderModule {
	if c.LinkMembership == nil {
		panic("order.NewOrderModule 缺少 LinkMembership：membership ↔ order 是构造环，必须显式回接")
	}
	svc := orderservice.NewService(c.DB, c.Product, c.Stock, c.StockRows, c.Guest,
		c.Webhooks, c.Projects, c.Warehouses, c.WarehouseSource, c.StockProbe,
		c.Currencies, c.Membership)
	c.LinkMembership(svc)
	return &OrderModule{Service: svc, tasks: OrderBackgroundTasks(svc)}
}

// OrderSetupDeps 是挂载 order 入口时需要的平台句柄与页面读口。
type OrderSetupDeps struct {
	*platform.Platform

	Projects    projectcontract.ProjectService
	Products    productcontract.ProductService
	Warehouses  ordercontract.ReturnWarehouseSource
	Dict        sysconfigcontract.DictReader
	StockAlerts func(ctx context.Context, projectID string) (int, error)

	PublicMiddleware []gin.HandlerFunc
}

// Setup 挂载 order 的 API、后台页面与访客面。
func (m *OrderModule) Setup(d OrderSetupDeps) {
	SetupOrderRoutes(d.API, m.Service)
	SetupOrderPages(d.Registry, d.AdminPages, m.Service, d.Projects, d.Products,
		d.Warehouses, d.Dict, d.StockAlerts)
	SetupOrderPublicRoutes(d.Registry, d.Router, m.Service, d.PublicMiddleware...)
	if d.Tools != nil {
		m.RegisterTools(d.Tools, d.Idem)
	}
}

// RegisterTools 把 order 的 MCP 工具注册到应用工具表。
func (m *OrderModule) RegisterTools(tools *mcp.Registry, idem mcp.IdempotencyStore) {
	RegisterOrderTools(tools, idem, m.Service)
}

// Tasks 交出 order 的后台循环。
func (m *OrderModule) Tasks() []lifecycle.BackgroundTask {
	return m.tasks
}
