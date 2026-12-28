package routers

import (
	"context"
	affiliatehttp "go_wp/internal/module/affiliate/inbound/http"
	funnelhttp "go_wp/internal/module/funnel/inbound/http"
	giftcardhttp "go_wp/internal/module/giftcard/inbound/http"
	loyaltyhttp "go_wp/internal/module/loyalty/inbound/http"
	subscriptionhttp "go_wp/internal/module/subscription/inbound/http"

	carthttp "go_wp/internal/module/cart/inbound/http"
	correctionhttp "go_wp/internal/module/correction/inbound/http"
	customerhttp "go_wp/internal/module/customer/inbound/http"
	fxcontract "go_wp/internal/module/fx/contract"
	fxhttp "go_wp/internal/module/fx/inbound/http"
	"go_wp/internal/module/fx/outbound/ecb"
	inventoryhttp "go_wp/internal/module/inventory/inbound/http"
	inventoryservice "go_wp/internal/module/inventory/service"
	mailservice "go_wp/internal/module/mail/service"
	membershiphttp "go_wp/internal/module/membership/inbound/http"
	orderhttp "go_wp/internal/module/order/inbound/http"
	overviewhttp "go_wp/internal/module/overview/inbound/http"
	paymenthttp "go_wp/internal/module/payment/inbound/http"
	producthttp "go_wp/internal/module/product/inbound/http"
	purchasehttp "go_wp/internal/module/purchase/inbound/http"
	purchaseservice "go_wp/internal/module/purchase/service"
	userhttp "go_wp/internal/module/user/inbound/http"
	"go_wp/pkg/web"
)

func (a *assembly) installCommerce(w *moduleWiring) {
	projects := w.projects.Service

	w.products = producthttp.NewProductModule(producthttp.ProductDeps{
		Features: w.projects.Service,
		Platform: w.platform, MasterData: w.masterdata.Service,
		Projects:         w.projects.Service,
		Sites:            w.projects.Sites,
		PublicMiddleware: []web.Middleware{a.hostScopeMiddleware()},
	})
	products := w.products.Service

	w.inventories = inventoryhttp.NewInventoryModule(inventoryhttp.InventoryDeps{
		Platform: w.platform, CipherSecret: w.secret, Media: w.media.Service,
		Projects: w.projects.Service,
	})
	inventories := w.inventories.Service

	// overview 只读模块：只消费各域 contract，在有了 inventories 后构造。
	w.membership = membershiphttp.NewMembershipModule(membershiphttp.MembershipDeps{
		Features:         w.projects.Service,
		PublicMiddleware: []web.Middleware{a.hostScopeMiddleware(), userhttp.VisitorIdentityMiddleware(w.users.Service)},
		Platform:         w.platform, Projects: w.projects.Service,
		Users: w.users.Service,
	})
	members := w.membership.Service

	settings := w.sysconfig.Service
	users := w.users.Service

	// 汇率基础层：先构造，供 order 与后续模块只读调用。
	// 更正框架：基础横切能力，业务模块随后自行注册可冻结单据规格。
	w.corrections = correctionhttp.NewCorrectionModule(correctionhttp.CorrectionDeps{Platform: w.platform})

	w.fx = fxhttp.NewFxModule(fxhttp.FxDeps{
		Platform:  w.platform,
		SysConfig: settings,
		Dict:      settings,
		Providers: []fxcontract.RateProvider{ecb.New()},
		Projects:  w.projects.Service,
	})
	// 邮件商品卡片块：经 mail 的 contract 端口直接接 product 服务与 fx 主币种，组合根接线。
	if w.mail != nil && w.mail.Service != nil {
		w.mail.Service.Link(mailservice.MailLinkDeps{ProductCard: products})
	}
	w.giftCards = giftcardhttp.NewGiftCardModule(giftcardhttp.Deps{
		Platform: w.platform, Projects: projects, Sites: w.projects.Sites, Users: users, PublicMiddleware: []web.Middleware{a.hostScopeMiddleware(), userhttp.VisitorIdentityMiddleware(users)}})
	w.orders = orderhttp.NewOrderModule(orderhttp.OrderDeps{
		Features:       w.projects.Service,
		GiftCards:      w.giftCards.Service,
		Platform:       w.platform,
		Sites:          w.projects.Sites,
		Product:        products,
		Inventory:      inventories,
		Guest:          users,
		Customers:      users,
		Webhooks:       w.webhooks.Service,
		FX:             w.fx.Service,
		Mail:           w.mail.Service,
		Media:          w.media.Service,
		Corrections:    w.corrections.Service,
		Membership:     members,
		LinkMembership: w.membership.LinkPurchaseSource(w.projects.Sites, products),
		Products:       products,
		Dict:           settings,
		Assignables:    w.assignables,
		StockAlerts: func(ctx context.Context, projectID string) (int, error) {
			res, err := inventories.StockAlert(ctx, projectID)
			if err != nil {
				return 0, err
			}
			return int(res.Alert), nil
		},
		PublicMiddleware: []web.Middleware{
			a.hostScopeMiddleware(),
			userhttp.VisitorIdentityMiddleware(users),
			userhttp.VisitorCSRFMiddleware(),
		},
		Projects: w.projects.Service,
	})

	w.customers = customerhttp.NewCustomerModule(customerhttp.CustomerDeps{
		Platform: w.platform, Users: users, Projects: projects, Orders: w.orders.Service,
		Membership: members, MembershipAdmin: members, MembershipTiers: members,
	})

	w.purchases = purchasehttp.NewPurchaseModule(purchasehttp.PurchaseDeps{
		Platform:    w.platform,
		Inventory:   inventories,
		MasterData:  w.masterdata.Service,
		Products:    products,
		Assignables: w.assignables,
		Media:       w.media.Service,
		Projects:    w.projects.Service,
	})
	// 采购在途流入库存预警：采购实现 inventory 的只读端口，禁止反向 import。
	inventories.Link(inventoryservice.InventoryLinkDeps{
		InTransit: w.purchases.Service,
		// 仓库发包回执：库存实现订单域 OutboundShippedListener（反向端口），发包即通知订单推进履约。
		ShippedListener: w.orders.Service,
	})
	// 采购可冻结单据（采购单/收货单/账单/付款）注册进更正框架：录错只走白名单更正。
	inventoryservice.RegisterOutboundCorrections(w.corrections.Service)
	purchaseservice.RegisterPurchaseCorrections(w.corrections.Service)
	w.purchases.Link(purchasehttp.PurchaseDeps{
		FX:          w.fx.Service,
		Corrections: w.corrections.Service,
	})

	// overview 只读模块：消费库存与采购两域 contract（在两者就位后构造）。
	w.overviews = overviewhttp.NewOverviewModule(overviewhttp.OverviewDeps{
		Platform: w.platform, Stock: inventories, Purchase: w.purchases.Service,
		Projects: w.projects.Service,
	})

	w.payments = paymenthttp.NewPaymentModule(paymenthttp.PaymentDeps{
		GiftCards:        w.giftCards.Service,
		Platform:         w.platform,
		CipherSecret:     w.secret,
		Orders:           w.orders.Service,
		Projects:         w.projects.Service,
		PublicMiddleware: []web.Middleware{a.hostScopeMiddleware(), userhttp.VisitorIdentityMiddleware(users)},
	})
	// 订单只持自域退款窄端口，由支付服务直接实现并在组合根接通。
	w.orders.LinkRefund(w.payments.Service)

	w.carts = carthttp.NewCartModule(carthttp.CartDeps{
		Features:       w.projects.Service,
		SavedLists:     users,
		Platform:       w.platform,
		Orders:         w.orders.Service,
		Payments:       w.payments.Service,
		Product:        products,
		ModuleSettings: projects,
		Projects:       projects,
		Sites:          w.projects.Sites,
		Mail:           w.mail.Service,
		UserEmail: func(ctx context.Context, userID uint64) (string, error) {
			basic, err := users.GetBasic(ctx, userID)
			if err != nil || basic == nil {
				return "", err
			}
			return basic.Email, nil
		},
		PublicMiddleware: []web.Middleware{
			a.hostScopeMiddleware(),
			userhttp.VisitorIdentityMiddleware(users),
			userhttp.VisitorCSRFMiddleware(),
		},
	})
	w.customers.Link(customerhttp.CustomerLinkDeps{
		AbandonedCarts: w.carts.Service,
		ChurnMonitor:   w.orders.Service,
	})
	publicMW := []web.Middleware{a.hostScopeMiddleware(), userhttp.VisitorIdentityMiddleware(users), userhttp.VisitorCSRFMiddleware()}
	w.loyalty = loyaltyhttp.NewLoyaltyModule(loyaltyhttp.LoyaltyDeps{Platform: w.platform, Orders: w.orders.Service, Projects: projects, Sites: w.projects.Sites, PublicMiddleware: publicMW})
	w.affiliate = affiliatehttp.NewAffiliateModule(affiliatehttp.AffiliateDeps{Platform: w.platform, Orders: w.orders.Service, Projects: projects, Sites: w.projects.Sites, PublicMiddleware: publicMW})
	w.subscription = subscriptionhttp.NewSubscriptionModule(subscriptionhttp.SubscriptionDeps{Platform: w.platform, Orders: w.orders.Service, Products: products, Payments: w.payments.Service, Projects: projects, Sites: w.projects.Sites, PublicMiddleware: publicMW})
	w.funnel = funnelhttp.NewFunnelModule(funnelhttp.FunnelDeps{Platform: w.platform, Orders: w.orders.Service, Payments: w.payments.Service, Products: products, Projects: projects, Sites: w.projects.Sites, PublicMiddleware: publicMW})

}
