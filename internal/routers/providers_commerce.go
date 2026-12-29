package routers

import (
	"context"

	carthttp "go_wp/internal/module/cart/http"
	fxcontract "go_wp/internal/module/fx/contract"
	fxhttp "go_wp/internal/module/fx/http"
	"go_wp/internal/module/fx/outbound/ecb"
	inventoryservice "go_wp/internal/module/inventory/service"
	mailservice "go_wp/internal/module/mail/service"
	orderhttp "go_wp/internal/module/order/http"
	producthttp "go_wp/internal/module/product/http"
	purchasehttp "go_wp/internal/module/purchase/http"
	purchaseservice "go_wp/internal/module/purchase/service"
	"go_wp/pkg/web"
)

func (w *moduleWiring) provideProduct() producthttp.ProductDeps {
	return producthttp.ProductDeps{PublicMiddleware: []web.Middleware{w.a.hostScopeMiddleware()}}
}

func (w *moduleWiring) readyProduct() error {
	// 邮件商品卡片通过 mail 的只读端口读取商品。
	if w.mail != nil && w.mail.Service != nil {
		w.mail.Service.Link(mailservice.MailLinkDeps{ProductCard: w.products.Service})
	}
	return nil
}

func (w *moduleWiring) provideFx() fxhttp.FxDeps {
	return fxhttp.FxDeps{Providers: []fxcontract.RateProvider{ecb.New()}}
}

func (w *moduleWiring) provideOrder() orderhttp.OrderDeps {
	inventories := w.inventories.Service
	return orderhttp.OrderDeps{
		LinkMembership: w.membership.LinkPurchaseSource(w.projects.Sites, w.products.Service),
		StockAlerts: func(ctx context.Context, projectID string) (int, error) {
			res, err := inventories.StockAlert(ctx, projectID)
			if err != nil {
				return 0, err
			}
			return int(res.Alert), nil
		},
	}
}

func (w *moduleWiring) readyPurchase() error {
	// 库存预警读取采购在途量，出库发包后通知订单推进履约。
	w.inventories.Service.Link(inventoryservice.InventoryLinkDeps{
		InTransit:       w.purchases.Service,
		ShippedListener: w.orders.Service,
	})
	inventoryservice.RegisterOutboundCorrections(w.corrections.Service)
	purchaseservice.RegisterPurchaseCorrections(w.corrections.Service)
	w.purchases.Link(purchasehttp.PurchaseDeps{
		FX:          w.fx.Service,
		Corrections: w.corrections.Service,
	})
	return nil
}

func (w *moduleWiring) readyPayment() error {
	// 支付服务实现订单模块的退款端口。
	w.orders.LinkRefund(w.payments.Service)
	return nil
}

func (w *moduleWiring) provideCart() carthttp.CartDeps {
	users := w.users.Service
	return carthttp.CartDeps{
		UserEmail: func(ctx context.Context, userID uint64) (string, error) {
			basic, err := users.GetBasic(ctx, userID)
			if err != nil || basic == nil {
				return "", err
			}
			return basic.Email, nil
		},
	}
}
