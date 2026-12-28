package projecthttp

import (
	projectservice "go_wp/internal/module/project/service"
	mw "go_wp/pkg/middleware"
	"go_wp/pkg/web"
	"testing"
)

func TestSiteEditGuards(t *testing.T) {
	router := web.New(nil)
	setupSitePages(router.Group("/admin"), nil, &projectservice.SiteService{})
	const edit = "/admin/sites/edit"
	save, ok := router.RouteMeta("POST", "/admin/sites/update", mw.RouteAuthzMetaKey)
	target, found := router.RouteMeta("GET", edit, mw.RouteAuthzMetaKey)
	if !ok || !found || save != target || target != (mw.AuthzTarget{Obj: "/api/project/update", Act: "POST"}) {
		t.Fatalf("编辑抽屉与保存权限不一致 %v %v", target, save)
	}
	extra, ok := router.RouteMeta("GET", edit, mw.AdditionalAuthzKey)
	targets, typed := extra.(*[]mw.AuthzTarget)
	if !ok || !typed || len(*targets) != 1 || (*targets)[0] != (mw.AuthzTarget{Obj: "/api/sites/{id}", Act: "GET"}) {
		t.Fatalf("站点编辑缺少读取权限 %v", extra)
	}
}
