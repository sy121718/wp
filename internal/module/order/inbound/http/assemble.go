package orderhttp

import (
	"context"
	"errors"

	aicontract "go_wp/internal/module/ai/contract"
	inventorycontract "go_wp/internal/module/inventory/contract"
	orderstock "go_wp/internal/module/inventory/outbound/orderstock"
	membershipcontract "go_wp/internal/module/membership/contract"
	ordercontract "go_wp/internal/module/order/contract"
	ordermcp "go_wp/internal/module/order/inbound/mcp"
	orderservice "go_wp/internal/module/order/service"
	productcontract "go_wp/internal/module/product/contract"
	projectcontract "go_wp/internal/module/project/contract"
	sysconfigcontract "go_wp/internal/module/sysconfig/contract"
	usercontract "go_wp/internal/module/user/contract"
	userhttp "go_wp/internal/module/user/inbound/http"
	webhookcontract "go_wp/internal/module/webhook/contract"
	"go_wp/pkg/mcp"
	"go_wp/pkg/wiring"
)

// Assemble 是订单模块的装配入口：用商品、库存操作面、访客账号补齐、事件派发四份
// 契约构造服务，挂后台 API / 页面组与访客面，注册订单各类工具，交出订单能力。
//
// 构造型依赖（商品、库存侧 StockOperator、用户、webhook、工程、系统配置）都在本
// 模块之前装配，直接取；仓库解析、发货库存探针、销售页库存告警与会员身份是注入型
// 依赖（会员在本模块之后装配），延迟到 Resolve 阶段接线。
func Assemble(caps *wiring.Caps) {
	db := wiring.DB(caps)
	projects := wiring.Must[projectcontract.ProjectService](caps, projectcontract.CapProjectService)
	products := wiring.Must[productcontract.ProductService](caps, productcontract.CapProductService)
	stock := wiring.Must[*orderstock.Operator](caps, inventorycontract.CapStockOperator)
	inventory := wiring.Must[inventorycontract.InventoryService](caps, inventorycontract.CapInventoryService)
	users := wiring.Must[usercontract.UserService](caps, usercontract.CapUserService)
	dispatcher := wiring.Must[webhookcontract.Dispatcher](caps, webhookcontract.CapDispatcher)
	dict := wiring.Must[sysconfigcontract.DictReader](caps, wiring.KeySysConfigDict)

	svc, tasks := SetupOrderRoutes(wiring.AuthorizedAPI(caps), db, products, stock, users, dispatcher, projects,
		wiring.AdminPages(caps), orderstock.NewWarehouseSource(inventory), dict)
	caps.Provide(ordercontract.CapOrderService, svc)
	caps.AddTasks(tasks...)

	concrete, ok := svc.(*orderservice.Service)
	if !ok {
		panic("订单模块装配返回的不是具体 service（退货仓库 / 库存行 / 会员等注入点无法接线）")
	}
	// 库存行定位：改库存时按（变体, 仓库）定位库存行，与下单占用同一份操作面。
	concrete.SetStockRowLocator(stock)

	wireOrderStockPorts(caps, concrete)
	wireOrderMembership(caps, concrete)
	mountPublicOrderRoutes(caps, svc, users)
	registerOrderTools(caps, svc)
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
