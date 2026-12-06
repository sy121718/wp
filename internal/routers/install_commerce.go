package routers

import (
	"context"
	mailservice "go_wp/internal/module/mail/service"
	"go_wp/internal/module/product/outbound/mailcard"

	carthttp "go_wp/internal/module/cart/inbound/http"
	correctionhttp "go_wp/internal/module/correction/inbound/http"
	fxcontract "go_wp/internal/module/fx/contract"
	fxhttp "go_wp/internal/module/fx/inbound/http"
	"go_wp/internal/module/fx/outbound/ecb"
	inventoryhttp "go_wp/internal/module/inventory/inbound/http"
	"go_wp/internal/module/inventory/outbound/mediaatt"
	"go_wp/internal/module/inventory/outbound/orderstock"
	"go_wp/internal/module/inventory/outbound/purchasestock"
	inventoryservice "go_wp/internal/module/inventory/service"
	membershiphttp "go_wp/internal/module/membership/inbound/http"
	orderhttp "go_wp/internal/module/order/inbound/http"
	"go_wp/internal/module/order/outbound/currencydict"
	overviewhttp "go_wp/internal/module/overview/inbound/http"
	paymenthttp "go_wp/internal/module/payment/inbound/http"
	"go_wp/internal/module/payment/outbound/orderrefund"
	producthttp "go_wp/internal/module/product/inbound/http"
	purchasehttp "go_wp/internal/module/purchase/inbound/http"
	purchasemediaatt "go_wp/internal/module/purchase/outbound/mediaatt"
	userhttp "go_wp/internal/module/user/inbound/http"
	"go_wp/pkg/web"
)

func (a *assembly) installCommerce(w *moduleWiring) {
	projects := w.projects.Service

	w.products = producthttp.NewProductModule(producthttp.ProductDeps{
		Platform: w.platform, MasterData: w.masterdata.Service,
		Projects: w.projects.Service,
	})
	products := w.products.Service

	w.inventories = inventoryhttp.NewInventoryModule(inventoryhttp.InventoryDeps{
		Platform: w.platform, CipherSecret: w.secret, Attachments: mediaatt.New(w.media.Service),
		Projects: w.projects.Service,
	})
	inventories := w.inventories.Service

	// overview 只读模块：只消费各域 contract，在有了 inventories 后构造。
	w.membership = membershiphttp.NewMembershipModule(membershiphttp.MembershipDeps{Platform: w.platform})
	members := w.membership.Service

	settings := w.sysconfig.Service
	users := w.users.Service
	stock := orderstock.New(inventories)

	// 汇率基础层：先构造，供 order 与后续模块只读调用。
	// 更正框架：基础横切能力，业务模块随后自行注册可冻结单据规格。
	w.corrections = correctionhttp.NewCorrectionModule(correctionhttp.CorrectionDeps{Platform: w.platform})

	w.fx = fxhttp.NewFxModule(fxhttp.FxDeps{
		Platform:  w.platform,
		SysConfig: settings,
		Providers: []fxcontract.RateProvider{ecb.New()},
		Projects:  w.projects.Service,
	})
	// 邮件商品卡片块：经 mail 的 contract 端口读 product 事实与 fx 主币种，组合根接线。
	if w.mail != nil && w.mail.Service != nil {
		w.mail.Service.Link(mailservice.MailLinkDeps{ProductCard: mailcard.New(products, w.fx.Service)})
	}
	w.orders = orderhttp.NewOrderModule(orderhttp.OrderDeps{
		Platform:        w.platform,
		Product:         products,
		ProductFacts:    products,
		Stock:           stock,
		StockRows:       stock,
		Guest:           users,
		Webhooks:        w.webhooks.Service,
		Warehouses:      orderstock.NewWarehouseResolver(inventories),
		WarehouseSource: orderstock.NewWarehouseSource(inventories),
		StockProbe:      orderstock.NewShipProbe(inventories, products),
		Currencies:      currencydict.New(settings),
		FX:              w.fx.Service,
		Outbound:        orderstock.New(inventories),
		Corrections:     w.corrections.Service,
		Membership:      members,
		LinkMembership:  w.membership.LinkPurchaseSource(),
		Products:        products,
		Dict:            settings,
		Assignables:     w.assignables,
		StockAlerts: func(ctx context.Context, projectID string) (int, error) {
			res, err := inventories.StockAlert(ctx, projectID)
			if err != nil {
				return 0, err
			}
			return int(res.Alert), nil
		},
		PublicMiddleware: []web.Middleware{
			userhttp.VisitorIdentityMiddleware(users),
			userhttp.VisitorCSRFMiddleware(),
		},
		Projects: w.projects.Service,
	})

	w.purchaseStock = purchasestock.New(inventories, inventories, inventories)
	w.purchases = purchasehttp.NewPurchaseModule(purchasehttp.PurchaseDeps{
		Platform:    w.platform,
		Stock:       w.purchaseStock,
		MasterData:  w.masterdata.Service,
		Catalog:     purchasestock.NewCatalog(products, inventories),
		Assignables: w.assignables,
		Attachments: purchasemediaatt.New(w.media.Service),
		Projects:    w.projects.Service,
	})
	// 采购在途流入库存预警：采购实现 inventory 的只读端口，禁止反向 import。
	w.purchases.Service.SetFX(w.fx.Service)
	inventories.Link(inventoryservice.InventoryLinkDeps{
		InTransit: w.purchases.Service,
		// 仓库发包回执：库存实现订单域 OutboundShippedListener（反向端口），发包即通知订单推进履约。
		ShippedListener: w.orders.Service,
	})
	// 采购可冻结单据（采购单/收货单/账单/付款）注册进更正框架：录错只走白名单更正。
	purchasehttp.RegisterPurchaseCorrections(w.corrections.Service)
	w.purchases.Service.SetCorrections(w.corrections.Service)

	// overview 只读模块：消费库存与采购两域 contract（在两者就位后构造）。
	w.overviews = overviewhttp.NewOverviewModule(overviewhttp.OverviewDeps{
		Platform: w.platform, Stock: inventories, Purchase: w.purchases.Service,
		Projects: w.projects.Service,
	})

	w.payments = paymenthttp.NewPaymentModule(paymenthttp.PaymentDeps{
		Platform: w.platform, CipherSecret: w.secret, Orders: w.orders.Service,
		Projects: w.projects.Service,
	})
	// 订单只持自域退款窄端口，支付适配器在此一次接通两个模块的退款契约。
	w.orders.LinkRefund(orderrefund.New(w.payments.Service))

	w.carts = carthttp.NewCartModule(carthttp.CartDeps{
		Platform:       w.platform,
		Orders:         w.orders.Service,
		Payments:       w.payments.Service,
		Product:        products,
		Availability:   products,
		Membership:     members,
		ShippingPolicy: projects,
		PublicMiddleware: []web.Middleware{
			userhttp.VisitorIdentityMiddleware(users),
			userhttp.VisitorCSRFMiddleware(),
		},
	})
}
