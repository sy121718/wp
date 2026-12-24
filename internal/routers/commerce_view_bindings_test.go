package routers

import (
	"testing"

	carthttp "go_wp/internal/module/cart/inbound/http"
	cartservice "go_wp/internal/module/cart/service"
	orderhttp "go_wp/internal/module/order/inbound/http"
	orderservice "go_wp/internal/module/order/service"
	purchasehttp "go_wp/internal/module/purchase/inbound/http"
	purchaseservice "go_wp/internal/module/purchase/service"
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
		(&orderhttp.OrderModule{Service: new(orderservice.Service), Deps: orderhttp.OrderDeps{Platform: p}}).Setup()
		want := map[string]struct {
			method, name, template string
			protocol               web.Protocol
		}{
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
