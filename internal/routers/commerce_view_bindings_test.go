package routers

import (
	"testing"

	carthttp "go_wp/internal/module/cart/inbound/http"
	cartservice "go_wp/internal/module/cart/service"
	customerhttp "go_wp/internal/module/customer/inbound/http"
	orderhttp "go_wp/internal/module/order/inbound/http"
	orderservice "go_wp/internal/module/order/service"
	purchasehttp "go_wp/internal/module/purchase/inbound/http"
	purchaseservice "go_wp/internal/module/purchase/service"
	userservice "go_wp/internal/module/user/service"
	"go_wp/internal/templates"
	"go_wp/pkg/platform"
	"go_wp/pkg/web"
)

func TestCommerceViewBindings(t *testing.T) {
	for _, dev := range []bool{true, false} {
		r := web.New(templates.NewJetHTMLRender("internal/templates", dev))
		p := &platform.Platform{Router: r, API: r.Group("/api"), AdminPages: r.Group("/admin").Page()}
		(&carthttp.CartModule{Service: new(cartservice.Service), Deps: carthttp.CartDeps{Platform: p}}).Setup()
		(&purchasehttp.PurchaseModule{Service: new(purchaseservice.Service), Deps: purchasehttp.PurchaseDeps{Platform: p}}).Setup()
		orders := new(orderservice.Service)
		(&orderhttp.OrderModule{Service: orders, Deps: orderhttp.OrderDeps{Platform: p}}).Setup()
		customers := customerhttp.NewCustomerModule(customerhttp.CustomerDeps{Platform: p, Users: new(userservice.Service), Orders: orders})
		customers.Setup()
		want := map[string]struct {
			method, name, template string
			protocol               web.Protocol
		}{
			"/admin/customers":                       {"GET", "admin.user.customers", "admin/user/customers.html", web.ProtocolHTMLPage},
			"/admin/customers/overview/rfm":          {"GET", "admin.user.customersOverviewRfm", "admin/user/components/customer_rfm_panel.html", web.ProtocolHTMLFragment},
			"/admin/cart/abandoned":                  {"GET", "admin.cart.abandoned", "admin/cart/abandoned_carts.html", web.ProtocolHTMLPage},
			"/admin/inventory/purchases/return-form": {"GET", "admin.purchase.purchasesReturnForm", "admin/purchase/drawers/purchase_return_form.html", web.ProtocolHTMLFragment},
			"/admin/orders/bulk-finish":              {"POST", "admin.order.bulkFinish", "admin/order/components/order_bulk_finish_result.html", web.ProtocolHTMLFragment},
		}
		for path := range want {
			if err := r.Group(path).BindViews(); err != nil {
				t.Fatalf("dev=%v %s: %v", dev, path, err)
			}
		}
		for _, route := range r.Routes() {
			if expected, ok := want[route.Path]; ok && route.Method == expected.method {
				if route.Protocol != expected.protocol || route.Name != expected.name || route.View.Template != expected.template || route.View.Block != "" {
					t.Errorf("dev=%v 路由 %+v，期望 %+v", dev, route, expected)
				}
				delete(want, route.Path)
			}
		}
		if len(want) > 0 {
			t.Fatalf("dev=%v 缺少路由 %v", dev, want)
		}
	}
}
