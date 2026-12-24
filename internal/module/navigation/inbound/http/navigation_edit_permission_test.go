package navigationhttp_test

import (
	"context"
	navigationcontract "go_wp/internal/module/navigation/contract"
	navigationdto "go_wp/internal/module/navigation/dto"
	navigationhttp "go_wp/internal/module/navigation/inbound/http"
	projectcontract "go_wp/internal/module/project/contract"
	"go_wp/internal/templates"
	"go_wp/pkg/casbin"
	mw "go_wp/pkg/middleware"
	"go_wp/public/test/support"
	"net/http"
	"net/http/httptest"
	"testing"

	"go_wp/pkg/web"
)

type editPermissionNavigation struct {
	navigationcontract.NavigationService
	getCalls int
}

func (s *editPermissionNavigation) Get(_ context.Context, _ *navigationdto.GetReq) (*navigationdto.NavigationResp, error) {
	s.getCalls++
	return nil, nil
}

// TestNavigationEditUsesPostUpdatePermission 验证编辑抽屉登记的是 POST 更新权限。
//
// 这里按生产注册同形成立路由：编辑入口是 GET，鉴权对象却必须指向
// 「更新导航」这个操作，而不是按请求方法猜权限。
func TestNavigationEditUsesPostUpdatePermission(t *testing.T) {
	db := support.NewMigratedPGTestDB(t)
	if err := casbin.Close(); err != nil {
		t.Fatal(err)
	}
	if err := casbin.InitCasbin(db); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = casbin.Close() })

	svc := &editPermissionNavigation{}
	r := web.New(templates.NewJetHTMLRender("../../../../templates", true))
	pages := r.Group("/admin", func(c *web.Ctx) { c.Set("user_id", int64(987654321)) })
	handle := navigationhttp.NewHandle(svc, projectcontract.ProjectService(nil), nil)
	pages.GET("/navigations/edit",
		mw.CasbinMiddlewareForPathAs("/api/navigation/update", http.MethodPost),
		handle.NavigationEditPage).Page(navigationhttp.NavigationEditPageTemplate)
	if err := r.Group("/admin/navigations/edit").BindViews(); err != nil {
		t.Fatal(err)
	}

	request := func() int {
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/admin/navigations/edit?id=row-1&project=project-1&kind=header", nil))
		return rec.Code
	}
	if status := request(); status != http.StatusForbidden || svc.getCalls != 0 {
		t.Fatalf("没有更新权限应在读行前拒绝: status=%d get=%d", status, svc.getCalls)
	}
	if _, err := casbin.GetEnforcer().AddPolicy("987654321", "/api/navigation/update", http.MethodPost, "navigation:update"); err != nil {
		t.Fatal(err)
	}

	if status := request(); status != http.StatusNotFound || svc.getCalls != 1 {
		t.Fatalf("真实 POST 更新权限应允许 GET 入口: status=%d get=%d", status, svc.getCalls)
	}
}
