package routers

import (
	"context"

	"github.com/gin-gonic/gin"

	carthttp "go_wp/internal/module/cart/inbound/http"
	inventoryhttp "go_wp/internal/module/inventory/inbound/http"
	"go_wp/internal/module/inventory/outbound/mediaatt"
	"go_wp/internal/module/inventory/outbound/orderstock"
	"go_wp/internal/module/inventory/outbound/purchasestock"
	membershiphttp "go_wp/internal/module/membership/inbound/http"
	orderhttp "go_wp/internal/module/order/inbound/http"
	"go_wp/internal/module/order/outbound/currencydict"
	producthttp "go_wp/internal/module/product/inbound/http"
	purchasehttp "go_wp/internal/module/purchase/inbound/http"
	purchasemediaatt "go_wp/internal/module/purchase/outbound/mediaatt"
	userhttp "go_wp/internal/module/user/inbound/http"
)

func (a *assembly) installCommerce(w *moduleWiring) {
	projects := w.projects.Service

	w.products = producthttp.NewProductModule(producthttp.ProductDeps{
		Core: w.core, MasterData: w.masterdata.Service,
	})
	products := w.products.Service

	w.inventories = inventoryhttp.NewInventoryModule(inventoryhttp.InventoryDeps{
		Core: w.core, CipherSecret: w.secret, Attachments: mediaatt.New(w.media.Service),
	})
	inventories := w.inventories.Service

	w.membership = membershiphttp.NewMembershipModule(membershiphttp.MembershipDeps{Core: w.core})
	members := w.membership.Service

	settings := w.sysconfig.Service
	users := w.users.Service
	stock := orderstock.New(inventories)
	w.orders = orderhttp.NewOrderModule(orderhttp.OrderDeps{
		Core:            w.core,
		Product:         products,
		Stock:           stock,
		StockRows:       stock,
		Guest:           users,
		Webhooks:        w.webhooks.Service,
		Warehouses:      orderstock.NewWarehouseResolver(inventories),
		WarehouseSource: orderstock.NewWarehouseSource(inventories),
		StockProbe:      orderstock.NewShipProbe(inventories, products),
		Currencies:      currencydict.New(settings),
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
		PublicMiddleware: []gin.HandlerFunc{
			userhttp.VisitorIdentityMiddleware(users),
			userhttp.VisitorCSRFMiddleware(),
		},
	})

	w.purchaseStock = purchasestock.New(inventories, inventories, inventories)
	w.purchases = purchasehttp.NewPurchaseModule(purchasehttp.PurchaseDeps{
		Core:        w.core,
		Stock:       w.purchaseStock,
		VariantCost: products,
		MasterData:  w.masterdata.Service,
		Catalog:     purchasestock.NewCatalog(products, inventories),
		Assignables: w.assignables,
		Attachments: purchasemediaatt.New(w.media.Service),
	})

	w.carts = carthttp.NewCartModule(carthttp.CartDeps{
		Core:           w.core,
		Orders:         w.orders.Service,
		Product:        products,
		Availability:   products,
		Membership:     members,
		ShippingPolicy: projects,
		PublicMiddleware: []gin.HandlerFunc{
			userhttp.VisitorIdentityMiddleware(users),
			userhttp.VisitorCSRFMiddleware(),
		},
	})
}
