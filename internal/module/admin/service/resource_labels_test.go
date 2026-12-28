package adminservice

import (
	admincontract "go_wp/internal/module/admin/contract"
	admindto "go_wp/internal/module/admin/dto"
	adminmodel "go_wp/internal/module/admin/model"
	"testing"
)

func TestResourceLabelsMatchRegisteredTargets(t *testing.T) {
	var svc Service
	svc.SetResourceRoutes([]admindto.ResourceRoute{
		{Path: "/admin/new", Method: "GET", APIPath: "/api/create", APIMethod: "POST"},
		{Path: "/admin/save", Method: "POST", APIPath: "/api/create", APIMethod: "POST"},
		{Path: "/admin/other", Method: "GET", APIPath: "/api/other", APIMethod: "GET"},
	})
	code, titleKey := "test", "createTitle"
	target := adminmodel.MenuEntity{Title: "新建", PermissionCode: &code, APIPath: "/api/create", APIMethod: "POST", Status: adminmodel.MenuStatusEnabled, Type: adminmodel.MenuTypeMenu, IsHidden: 1}
	exact := target
	exact.PermissionCode = nil
	exact.Path, exact.Method, exact.Title, exact.Icon, exact.TitleKey = "/admin/new", "GET", "创建记录", "plus", &titleKey
	bad := exact
	bad.Path = "/admin/other"
	disabled := exact
	disabled.Status = 0
	disabled.Title = "停用"
	labels := svc.indexLabels([]adminmodel.MenuEntity{target, bad, disabled, exact})
	if len(labels) != 2 || labels[admincontract.ResourceKey{Path: "/admin/new", Method: "GET"}] != (admincontract.ResourceLabel{Title: "创建记录", Icon: "plus", TitleKey: titleKey}) || labels[admincontract.ResourceKey{Path: "/admin/save", Method: "POST"}].Title != "新建" {
		t.Fatal(labels)
	}
}

func TestResourceLabelForCombinedPermission(t *testing.T) {
	var svc Service
	code := "media:optimize_start"
	row := adminmodel.MenuEntity{Title: "启动优化", PermissionCode: &code, Path: "/admin/media/optimization/start", Method: "POST", APIPath: "/admin/media/optimization/start", APIMethod: "POST", Status: adminmodel.MenuStatusEnabled, Type: adminmodel.MenuTypeMenu, IsHidden: 1}
	key := admincontract.ResourceKey{Path: row.Path, Method: row.Method}
	if labels := svc.indexLabels([]adminmodel.MenuEntity{row}); labels[key].Title != row.Title {
		t.Fatal("复合动作的主权限名称缺失")
	}
	row.PermissionCode = nil
	if labels := svc.indexLabels([]adminmodel.MenuEntity{row}); len(labels) != 0 {
		t.Fatal("未注册且无权限码的资源不可见")
	}
}
