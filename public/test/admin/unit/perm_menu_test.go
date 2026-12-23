package unit

import (
	"context"
	"errors"
	"testing"

	"github.com/jackc/pgx/v5/pgconn"
	admindto "go_wp/internal/module/admin/dto"
	adminenums "go_wp/internal/module/admin/enums"
	adminmodel "go_wp/internal/module/admin/model"
)

func TestResourceCreatesRegisteredRouteAndExternalLink(t *testing.T) {
	e := setupEnv(t)
	ctx := context.Background()
	e.svc.SetResourceRoutes([]admindto.ResourceRoute{
		{Path: "/display", Method: "GET", APIPath: "/action", APIMethod: "POST", Navigable: true},
		{Path: "/action", Method: "POST", APIPath: "/action", APIMethod: "POST"},
	})
	for _, r := range []admindto.MenuCreateReq{
		{Title: "页面", Type: 2, Route: "GET /display"}, {Title: "操作", Type: 2, Route: "POST /action"},
		{Title: "外链", Type: 5, ExternalURL: "https://example.org/path"},
	} {
		wantErr(t, e.svc.MenuCreate(ctx, &r), "")
	}
	var page, action, link adminmodel.MenuEntity
	wantErr(t, e.db.Where("path = ?", "/display").First(&page).Error, "")
	wantErr(t, e.db.Where("path = ?", "/action").First(&action).Error, "")
	wantErr(t, e.db.Where("external_url = ?", "https://example.org/path").First(&link).Error, "")
	if page.PermissionCode == nil || page.APIMethod != "POST" || page.APIPath != "/action" || action.PermissionCode != nil || action.IsHidden != 1 || link.PermissionCode != nil {
		t.Fatal("授权目标映射错误")
	}
	wantErr(t, e.svc.MenuDelete(ctx, &admindto.MenuDeleteReq{ID: page.ID}), adminenums.ErrMenuReferenced)
	wantErr(t, e.svc.MenuUpdate(ctx, &admindto.MenuUpdateReq{ID: page.ID, Title: "目录", Type: 1, Status: 1}), adminenums.ErrMenuReferenced)
	for _, r := range []admindto.MenuCreateReq{
		{Title: "伪造", Type: 2, Route: "POST /display"}, {Title: "重复", Type: 2, Route: "GET /display"},
		{Title: "目录", Type: 1, Route: "GET /display"}, {Title: "外链", Type: 5, ExternalURL: "javascript:alert(1)"},
	} {
		if e.svc.MenuCreate(ctx, &r) == nil {
			t.Fatalf("意外接受非法资源 %+v", r)
		}
	}
}

func TestMenuUpdateCircleSelf(t *testing.T) {
	e := setupEnv(t)
	ctx := context.Background()

	setPageRoutes(e, "/circle")
	err := e.svc.MenuCreate(ctx, &admindto.MenuCreateReq{
		Title: "环菜单", Type: adminmodel.MenuTypeMenu, Route: "GET /circle",
	})
	wantErr(t, err, "")
	var menu adminmodel.MenuEntity
	if err := e.db.Where("title = ?", "环菜单").First(&menu).Error; err != nil {
		t.Fatalf("查询菜单失败: %v", err)
	}
	err = e.svc.MenuUpdate(ctx, &admindto.MenuUpdateReq{
		ID: menu.ID, Title: "环菜单", Type: adminmodel.MenuTypeMenu, Route: "GET /circle", ParentID: menu.ID, Status: 1,
	})
	wantErr(t, err, adminenums.ErrMenuCircle)
}

func TestMenuUpdateCircleDescendant(t *testing.T) {
	e := setupEnv(t)
	ctx := context.Background()

	setPageRoutes(e, "/p", "/c")

	if err := e.svc.MenuCreate(ctx, &admindto.MenuCreateReq{
		Title: "父", Type: adminmodel.MenuTypeMenu, Route: "GET /p",
	}); err != nil {
		t.Fatalf("创建父菜单失败: %v", err)
	}
	var parent adminmodel.MenuEntity
	if err := e.db.Where("title = ?", "父").First(&parent).Error; err != nil {
		t.Fatalf("查询父菜单失败: %v", err)
	}

	if err := e.svc.MenuCreate(ctx, &admindto.MenuCreateReq{
		Title: "子", Type: adminmodel.MenuTypeMenu, Route: "GET /c", ParentID: parent.ID,
	}); err != nil {
		t.Fatalf("创建子菜单失败: %v", err)
	}
	var child adminmodel.MenuEntity
	if err := e.db.Where("title = ?", "子").First(&child).Error; err != nil {
		t.Fatalf("查询子菜单失败: %v", err)
	}

	err := e.svc.MenuUpdate(ctx, &admindto.MenuUpdateReq{
		ID: parent.ID, Title: "父", Type: adminmodel.MenuTypeMenu, Route: "GET /p", ParentID: child.ID, Status: 1,
	})
	wantErr(t, err, adminenums.ErrMenuCircle)
}

func TestMenuUpdateSystemTypeImmutable(t *testing.T) {
	e := setupEnv(t)
	ctx := context.Background()

	setPageRoutes(e, "/sys")
	if err := e.svc.MenuCreate(ctx, &admindto.MenuCreateReq{
		Title: "系统菜单", Type: adminmodel.MenuTypeMenu, Route: "GET /sys",
	}); err != nil {
		t.Fatalf("创建菜单失败: %v", err)
	}
	var menu adminmodel.MenuEntity
	if err := e.db.Where("title = ?", "系统菜单").First(&menu).Error; err != nil {
		t.Fatalf("查询菜单失败: %v", err)
	}
	if err := e.db.Model(&adminmodel.MenuEntity{}).Where("id = ?", menu.ID).Update("is_system", 1).Error; err != nil {
		t.Fatalf("设置系统菜单失败: %v", err)
	}

	err := e.svc.MenuUpdate(ctx, &admindto.MenuUpdateReq{
		ID: menu.ID, Title: "系统菜单", Type: adminmodel.MenuTypeDirectory, Status: 1,
	})
	wantErr(t, err, adminenums.ErrMenuIsSystem)
}

func TestMenuDeleteHasChildren(t *testing.T) {
	e := setupEnv(t)
	ctx := context.Background()

	setPageRoutes(e, "/pc", "/cc")
	if err := e.svc.MenuCreate(ctx, &admindto.MenuCreateReq{
		Title: "父菜单", Type: adminmodel.MenuTypeMenu, Route: "GET /pc",
	}); err != nil {
		t.Fatalf("创建父菜单失败: %v", err)
	}
	var parent adminmodel.MenuEntity
	if err := e.db.Where("title = ?", "父菜单").First(&parent).Error; err != nil {
		t.Fatalf("查询父菜单失败: %v", err)
	}
	if err := e.svc.MenuCreate(ctx, &admindto.MenuCreateReq{
		Title: "子菜单", Type: adminmodel.MenuTypeMenu, Route: "GET /cc", ParentID: parent.ID,
	}); err != nil {
		t.Fatalf("创建子菜单失败: %v", err)
	}

	err := e.svc.MenuDelete(ctx, &admindto.MenuDeleteReq{IDs: []uint64{parent.ID}})
	wantErr(t, err, adminenums.ErrMenuHasChildren)
}

func TestMenuDeleteSystemRejected(t *testing.T) {
	e := setupEnv(t)
	ctx := context.Background()

	setPageRoutes(e, "/sd")
	if err := e.svc.MenuCreate(ctx, &admindto.MenuCreateReq{
		Title: "待删系统菜单", Type: adminmodel.MenuTypeMenu, Route: "GET /sd",
	}); err != nil {
		t.Fatalf("创建菜单失败: %v", err)
	}
	var menu adminmodel.MenuEntity
	if err := e.db.Where("title = ?", "待删系统菜单").First(&menu).Error; err != nil {
		t.Fatalf("查询菜单失败: %v", err)
	}
	if err := e.db.Model(&adminmodel.MenuEntity{}).Where("id = ?", menu.ID).Update("is_system", 1).Error; err != nil {
		t.Fatalf("设置系统菜单失败: %v", err)
	}

	err := e.svc.MenuDelete(ctx, &admindto.MenuDeleteReq{IDs: []uint64{menu.ID}})
	wantErr(t, err, adminenums.ErrMenuIsSystem)
}

func TestMenuTreeBuild(t *testing.T) {
	e := setupEnv(t)
	ctx := context.Background()

	if err := e.db.Exec("DELETE FROM sys_resource").Error; err != nil {
		t.Fatalf("清理种子菜单失败: %v", err)
	}

	setPageRoutes(e, "/sub")

	if err := e.svc.MenuCreate(ctx, &admindto.MenuCreateReq{
		Title: "顶级目录", Type: adminmodel.MenuTypeDirectory,
	}); err != nil {
		t.Fatalf("创建目录失败: %v", err)
	}
	var dir adminmodel.MenuEntity
	if err := e.db.Where("title = ?", "顶级目录").First(&dir).Error; err != nil {
		t.Fatalf("查询目录失败: %v", err)
	}

	if err := e.svc.MenuCreate(ctx, &admindto.MenuCreateReq{
		Title: "子菜单X", Type: adminmodel.MenuTypeMenu, Route: "GET /sub", ParentID: dir.ID,
	}); err != nil {
		t.Fatalf("创建子菜单失败: %v", err)
	}

	// 孤儿行由历史数据造成，不是可创建的状态：MenuCreate 现在会锁父行，
	// 父不存在即 ErrMenuParentNotFound —— 这条生产校验不能为了造测试数据而削弱。
	// 树构建的容错必须仍然成立（父缺失的节点要升为根，不能被丢掉），所以这里
	// 直接写一条「父已不存在」的脏记录来复现历史现场。
	orphan := &adminmodel.MenuEntity{
		Title: "孤儿菜单", Type: adminmodel.MenuTypeMenu, Path: "/orphan", Method: "GET", APIPath: "/orphan", APIMethod: "GET", ParentID: 987654, Status: 1,
	}
	if err := e.db.WithContext(ctx).Create(orphan).Error; err != nil {
		t.Fatalf("写入历史孤儿菜单失败: %v", err)
	}

	tree, err := e.svc.MenuTree(ctx, &admindto.MenuTreeReq{})
	wantErr(t, err, "")
	if len(tree) != 2 {
		t.Fatalf("应有两个顶级（目录 + 孤儿）: %d", len(tree))
	}
	var dirNode *admindto.MenuTreeNode
	for i := range tree {
		if tree[i].Title == "顶级目录" {
			dirNode = &tree[i]
		}
	}
	if dirNode == nil {
		t.Fatalf("未找到顶级目录节点: %+v", tree)
	}
	if len(dirNode.Children) != 1 || dirNode.Children[0].Title != "子菜单X" {
		t.Fatalf("目录子节点不符: %+v", dirNode.Children)
	}
}

func TestMenuSoftDelete(t *testing.T) {
	e := setupEnv(t)
	ctx := context.Background()

	setPageRoutes(e, "/soft")
	if err := e.svc.MenuCreate(ctx, &admindto.MenuCreateReq{
		Title: "待软删", Type: adminmodel.MenuTypeMenu, Route: "GET /soft",
	}); err != nil {
		t.Fatalf("创建菜单失败: %v", err)
	}
	var menu adminmodel.MenuEntity
	if err := e.db.Where("title = ?", "待软删").First(&menu).Error; err != nil {
		t.Fatalf("查询菜单失败: %v", err)
	}

	err := e.svc.MenuDelete(ctx, &admindto.MenuDeleteReq{IDs: []uint64{menu.ID}})
	wantErr(t, err, "")

	var count int64
	if err := e.db.Model(&adminmodel.MenuEntity{}).Where("id = ? AND deleted_at IS NULL", menu.ID).Count(&count).Error; err != nil {
		t.Fatalf("查询失败: %v", err)
	}
	if count != 0 {
		t.Fatalf("软删除后应不可见")
	}

	var rawCount int64
	if err := e.db.Model(&adminmodel.MenuEntity{}).Where("id = ?", menu.ID).Count(&rawCount).Error; err != nil {
		t.Fatalf("查询失败: %v", err)
	}
	if rawCount != 1 {
		t.Fatalf("软删除应保留原始行")
	}
}

func TestBlankResourceTargets(t *testing.T) {
	e := setupEnv(t)
	ctx := context.Background()
	roleID := createRole(t, e, uniq("blank"), "占位资源测试")
	for _, typ := range []int{adminmodel.MenuTypeMenu, adminmodel.MenuTypeExternal} {
		title := uniq("空目标")
		wantErr(t, e.svc.MenuCreate(ctx, &admindto.MenuCreateReq{Title: title, Type: typ}), "")
		var parent adminmodel.MenuEntity
		wantErr(t, e.db.Where("title = ?", title).First(&parent).Error, "")
		if parent.Type != typ || parent.PermissionCode != nil || parent.APIPath != "" || parent.APIMethod != "" || parent.Path != "" || parent.Method != "" || parent.ExternalURL != "" {
			t.Fatalf("空目标保存错误：%+v", parent)
		}
		data, err := e.svc.MenuFormData(ctx, parent.ID)
		wantErr(t, err, "")
		if data.RouteMissing {
			t.Fatal("空白资源被误判为失效路由")
		}
		parents, err := e.svc.MenuParentOptions(ctx, 0)
		wantErr(t, err, "")
		found := false
		for _, p := range parents {
			if p.ID == parent.ID {
				found = !p.Disabled
			}
		}
		if !found {
			t.Fatal("空地址资源应可作为父项")
		}
		wantErr(t, e.svc.MenuCreate(ctx, &admindto.MenuCreateReq{Title: uniq("子项"), ParentID: parent.ID, Type: typ}), "")
		_, err = e.svc.RoleMenuSave(ctx, &admindto.RoleMenuSaveReq{RoleID: roleID, MenuIDs: []uint64{parent.ID}})
		wantErr(t, err, adminenums.ErrPermissionNotFound)
		if typ == adminmodel.MenuTypeExternal {
			wantErr(t, e.svc.MenuUpdate(ctx, &admindto.MenuUpdateReq{ID: parent.ID, Title: title, Type: typ, ExternalURL: "https://example.org", Status: 1}), adminenums.ErrMenuHasChildren)
		}
	}
	id := createPerm(t, e, uniq("retired"), "/retired-test")
	data, err := e.svc.MenuFormData(ctx, id)
	wantErr(t, err, "")
	if !data.RouteMissing || data.Detail.Path != "/retired-test" {
		t.Fatalf("已失效路由不能默认为空白：%+v", data.Detail)
	}
}

func TestResourceConstraintRejectsAuthorizationOnBlankTarget(t *testing.T) {
	e := setupEnv(t)
	for _, typ := range []int{adminmodel.MenuTypeMenu, adminmodel.MenuTypeExternal} {
		code := uniq("blank")
		for _, r := range []adminmodel.MenuEntity{
			{Title: "无入口带标识", Type: typ, PermissionCode: &code},
			{Title: "无入口带授权对象", Type: typ, APIPath: "/api/page/list", APIMethod: "GET"},
			{Title: "无入口带方法", Type: typ, Method: "GET"},
		} {
			err := e.db.Create(&r).Error
			var pgErr *pgconn.PgError
			if !errors.As(err, &pgErr) || pgErr.ConstraintName != "sys_resource_link" {
				t.Fatalf("空地址授权必须被资源约束拒绝，类型 %d，场景 %s，实际 %v", typ, r.Title, err)
			}
		}
	}
}
