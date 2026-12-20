package inventoryhttp

import (
	"net/http"
	"testing"

	inventoryservice "go_wp/internal/module/inventory/service"
	mw "go_wp/pkg/middleware"
	"go_wp/pkg/web"
)

// 直接挂载真实生产库存页面路由，断言 2 处 GuardPageAs 元数据保持 POST /api/inventory/stock/change 语义。
func TestInventoryProductionRoutesGuardMetadata(t *testing.T) {
	router := web.New(nil)
	admin := router.Group("/admin")
	var svc *inventoryservice.Service
	setupInventoryPages(admin, svc, nil, nil)

	want := []struct {
		method, path, obj, act string
	}{
		{http.MethodGet, "/admin/inventory/adjust", "/api/inventory/stock/change", http.MethodPost},
		{http.MethodGet, "/admin/inventory/stock", "/api/inventory/stock/change", http.MethodPost},
	}

	for _, tc := range want {
		raw, ok := router.RouteMeta(tc.method, tc.path, mw.RouteAuthzMetaKey)
		if !ok {
			t.Errorf("生产路由 %s %s 缺少 Guard* 授权元数据", tc.method, tc.path)
			continue
		}
		got, ok := raw.(mw.AuthzTarget)
		if !ok || got.Obj != tc.obj || got.Act != tc.act {
			t.Errorf("生产路由 %s %s 授权元数据 = %+v, want {%s %s}", tc.method, tc.path, raw, tc.obj, tc.act)
		}
	}
}
