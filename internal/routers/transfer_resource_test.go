package routers_test

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"go_wp/internal/middleware/adminctx"
	adminservice "go_wp/internal/module/admin/service"
	inventoryhttp "go_wp/internal/module/inventory/inbound/http"
	"go_wp/internal/routers"
	"go_wp/pkg/casbin"
	mw "go_wp/pkg/middleware"
	"go_wp/pkg/platform"
	"go_wp/pkg/view"
	"go_wp/pkg/web"
	"go_wp/public/test/support"
)

// 真实注册的动作入口需要读取和写入两项授权。复合入口不能单独授予，
// 但在已有两项权限后仍应使用操作本身的名称和图标。
func TestTransferActionResources(t *testing.T) {
	db := support.NewMigratedPGTestDB(t)
	svc := adminservice.NewService(db)
	e, err := casbin.NewMemoryEnforcerForTest()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(casbin.InstallEnforcerForTest(e))
	r := web.New(nil)
	routers.WireResourceViewForTest(r, false)
	t.Cleanup(func() { view.SetAdminPort(view.AdminPort{}) })
	p := &platform.Platform{
		DB: db, Router: r,
		API:        r.Group("/api", mw.CasbinMiddleware()).WithMeta(mw.RouteAuthzMetaKey, mw.AuthzTarget{}),
		AdminPages: r.Group("/admin").Page(),
	}
	inventoryhttp.NewInventoryModule(inventoryhttp.InventoryDeps{Platform: p}).Setup()
	routes := routers.ResourceRoutesForTest(r)
	svc.SetResourceRoutes(routes)
	const prefix = "/admin/inventory/transfers/action/"
	const detail = "/admin/inventory/transfers/detail"
	const api = "/api/inventory/transfer/"
	for _, rt := range routes {
		if strings.HasPrefix(rt.Path, prefix) {
			t.Fatalf("复合入口被当作可授予资源 %s", rt.Path)
		}
	}
	var uid int64
	var action string
	var result *view.Resource
	r.Fragment().GET("/probe", func(c *web.Ctx) { c.Set("user_id", uid); c.Next() }, adminctx.Navigation(svc), func(c *web.Ctx) {
		lookup := view.PrepareFragment(c, nil)["resource"].(func(string, string) *view.Resource)
		result = lookup(prefix+action+"?projectId=p1&id=7", "GET")
		c.WriteHeader(http.StatusNoContent)
	})
	for _, pol := range [][]string{
		{"1", detail, "GET", "read"},
		{"2", api + "approve", "POST", "approve"},
		{"3", detail, "GET", "read"},
		{"3", api + "approve", "POST", "approve"},
		{"4", detail, "GET", "read"},
		{"4", api + "reject", "POST", "reject"},
		{"4", api + "ship", "POST", "ship"},
		{"4", api + "receive", "POST", "receive"},
		{"4", api + "return", "POST", "return"},
	} {
		if _, err := e.AddPolicy(pol); err != nil {
			t.Fatal(err)
		}
	}
	for _, tc := range []struct {
		user        int64
		kind, title string
	}{
		{1, "approve", ""},
		{2, "approve", ""},
		{3, "approve", "同意调拨"},
		{3, "reject", ""},
		{4, "reject", "驳回调拨"},
		{4, "ship", "调拨出货"},
		{4, "receive", "调拨签收"},
		{4, "return", "调拨异常退回源仓"},
		{4, "cancel", ""},
	} {
		uid, action, result = tc.user, tc.kind, nil
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/probe", nil))
		if rec.Code != http.StatusNoContent {
			t.Fatalf("探针失败 %d %s", rec.Code, rec.Body.String())
		}
		if tc.title == "" {
			if result != nil {
				t.Errorf("用户 %d 不应获取 %s 资源 %+v", uid, action, result)
			}
		} else if result == nil || result.Title != tc.title || result.URL != prefix+action+"?projectId=p1&id=7" {
			t.Errorf("用户 %d 的 %s 标签或地址丢失 %+v", uid, action, result)
		}
	}
}
