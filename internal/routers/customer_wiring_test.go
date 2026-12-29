package routers

import (
	"strings"
	"testing"

	carthttp "go_wp/internal/module/cart/http"
	cartservice "go_wp/internal/module/cart/service"
	membershiphttp "go_wp/internal/module/membership/http"
	membershipservice "go_wp/internal/module/membership/service"
	orderhttp "go_wp/internal/module/order/http"
	orderservice "go_wp/internal/module/order/service"
	projecthttp "go_wp/internal/module/project/http"
	projectservice "go_wp/internal/module/project/service"
	userhttp "go_wp/internal/module/user/http"
	userservice "go_wp/internal/module/user/service"
	"go_wp/pkg/platform"
)

func TestCustomerMonitorWiring(t *testing.T) {
	w := moduleWiring{
		platform:   &platform.Platform{},
		users:      &userhttp.UserModule{Service: new(userservice.Service)},
		projects:   &projecthttp.ProjectModule{Service: new(projectservice.Service)},
		membership: &membershiphttp.MembershipModule{Service: new(membershipservice.Service)},
		orders:     &orderhttp.OrderModule{Service: new(orderservice.Service)},
	}
	carts := &carthttp.CartModule{Service: new(cartservice.Service)}
	if m, err := w.wireCustomer(carts); err != nil || m == nil {
		t.Fatalf("订单与弃购服务完整时应直接构造客户模块，实际 %v", err)
	}
	if m, err := w.wireCustomer(&carthttp.CartModule{}); m != nil || err == nil || !strings.Contains(err.Error(), "CustomerDeps.AbandonedCarts") {
		t.Fatalf("缺少购物车服务时应指出弃购读口，实际 %v", err)
	}
	// 客户订单与流失监控共用订单服务，构造时应在首个缺失字段停止。
	w.orders.Service = nil
	if m, err := w.wireCustomer(carts); m != nil || err == nil || !strings.Contains(err.Error(), "CustomerDeps.Orders") {
		t.Fatalf("缺少订单服务时应拒绝构造客户模块，实际 %v", err)
	}
}
