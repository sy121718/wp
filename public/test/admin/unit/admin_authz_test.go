package unit

import (
	"context"
	"net/http/httptest"
	"testing"

	admindto "go_wp/internal/module/admin/dto"
	adminenums "go_wp/internal/module/admin/enums"
	adminhttp "go_wp/internal/module/admin/http"
	adminmodel "go_wp/internal/module/admin/model"
	pkgcasbin "go_wp/pkg/casbin"
	"go_wp/pkg/platform"
	"go_wp/pkg/view"
	"go_wp/pkg/web"
)

func TestEffectivePermissionCodesMergesRoleAndDirect(t *testing.T) {
	e := setupEnv(t)
	ctx := context.Background()

	menuCode := "eff_menu_" + uniq("")
	btnCode := "eff_btn_" + uniq("")
	menuID := createPerm(t, e, menuCode, "/api/eff_menu")
	createPerm(t, e, btnCode, "/api/eff_btn")

	roleCode := "eff_role_" + uniq("")
	roleID := createRole(t, e, roleCode, "有效码角色")
	if _, err := e.svc.RoleMenuSave(ctx, &admindto.RoleMenuSaveReq{RoleID: roleID, MenuIDs: []uint64{menuID}}); err != nil {
		t.Fatalf("角色授权失败: %v", err)
	}
	userID := uint64(5252)
	if err := pkgcasbin.ReplaceUserRoleBindings(idStr(userID), []string{roleCode}); err != nil {
		t.Fatalf("绑定角色失败: %v", err)
	}

	if err := pkgcasbin.ReplaceUserPermissions(idStr(userID), [][3]string{{"/api/eff_btn", "GET", btnCode}}); err != nil {
		t.Fatalf("写入用户直接权限失败: %v", err)
	}

	codes, err := e.svc.EffectivePermissionCodes(ctx, userID)
	wantErr(t, err, "")
	got := map[string]bool{}
	for _, c := range codes {
		got[c] = true
	}
	if !got[menuCode] {
		t.Fatalf("角色继承的码应出现在有效权限集里: %v", codes)
	}
	if !got[btnCode] {
		t.Fatalf("用户直接授权的码应出现在有效权限集里: %v", codes)
	}

	if err := pkgcasbin.ReplaceUserPermissions(idStr(userID), [][3]string{
		{"/api/eff_btn", "GET", btnCode}, {"/api/eff_menu", "GET", menuCode},
	}); err != nil {
		t.Fatalf("写入重复直接权限失败: %v", err)
	}
	codes2, err := e.svc.EffectivePermissionCodes(ctx, userID)
	wantErr(t, err, "")
	seen := 0
	for _, c := range codes2 {
		if c == menuCode {
			seen++
		}
	}
	if seen != 1 {
		t.Fatalf("角色与直接权限重叠时应去重，实际出现 %d 次: %v", seen, codes2)
	}
}

func TestAdminMenuListDirectAndEffective(t *testing.T) {
	e := setupEnv(t)
	ctx := context.Background()

	codeA := "am_a_" + uniq("")
	codeB := "am_b_" + uniq("")
	idA := createPerm(t, e, codeA, "/api/am_a")
	idB := createPerm(t, e, codeB, "/api/am_b")

	userID := createWriteProbeAdmin(t, e, adminmodel.AdminStatusActive, uniq("user"))

	roleID := createRole(t, e, "am_role_"+uniq(""), "AM角色")
	if _, err := e.svc.RoleMenuSave(ctx, &admindto.RoleMenuSaveReq{RoleID: roleID, MenuIDs: []uint64{idA}}); err != nil {
		t.Fatalf("角色授权失败: %v", err)
	}
	if err := pkgcasbin.ReplaceUserRoleBindings(idStr(userID), []string{codeOfRole(t, e, roleID)}); err != nil {
		t.Fatalf("绑定角色失败: %v", err)
	}

	if err := pkgcasbin.ReplaceUserPermissions(idStr(userID), [][3]string{{"/api/am_b", "GET", codeB}}); err != nil {
		t.Fatalf("写入直接权限失败: %v", err)
	}

	res, err := e.svc.AdminMenuList(ctx, &admindto.AdminMenuListReq{UserID: userID})
	wantErr(t, err, "")
	if len(res.DirectMenuIDs) != 1 || res.DirectMenuIDs[0] != idB {
		t.Fatalf("直接菜单不符: %v", res.DirectMenuIDs)
	}
	if len(res.EffectiveMenuIDs) != 2 {
		t.Fatalf("有效菜单应含 A+B: %v", res.EffectiveMenuIDs)
	}
}

func TestAdminRoleSaveAndList(t *testing.T) {
	e := setupEnv(t)
	ctx := context.Background()

	code := "ar_" + uniq("")
	createRole(t, e, code, "用户角色")
	// 授予目标必须是真实的管理员行：AdminRoleSave 现在在事务里锁这一行，
	// 锁不到就是 ErrAdminNotFound —— 授权对象不存在，绑定不该凭空落下。
	userID := createAdminDB(t, e.db, uniq("aruser"), uniq("aruser")+"@example.com")

	_, err := e.svc.AdminRoleSave(ctx, &admindto.AdminRoleSaveReq{UserID: userID, RoleCodes: []string{code}})
	wantErr(t, err, "")

	list, err := e.svc.AdminRoleList(ctx, &admindto.AdminRoleListReq{UserID: userID})
	wantErr(t, err, "")
	if len(list.List) != 1 || list.List[0].RoleCode != code {
		t.Fatalf("角色列表不符: %+v", list.List)
	}
}

func TestBuildAuthorizedTree(t *testing.T) {
	e := setupEnv(t)
	ctx := context.Background()

	setPageRoutes(e, "/authz/m", "/noauth")
	if err := e.svc.MenuCreate(ctx, &admindto.MenuCreateReq{
		Title: "授权目录", Type: adminmodel.MenuTypeDirectory,
	}); err != nil {
		t.Fatalf("创建目录失败: %v", err)
	}
	var dir adminmodel.MenuEntity
	if err := e.db.Where("title = ?", "授权目录").First(&dir).Error; err != nil {
		t.Fatalf("查询目录失败: %v", err)
	}
	if err := e.svc.MenuCreate(ctx, &admindto.MenuCreateReq{
		Title: "授权菜单", Type: adminmodel.MenuTypeMenu, Route: "GET /authz/m",
		ParentID: dir.ID,
	}); err != nil {
		t.Fatalf("创建菜单失败: %v", err)
	}

	if err := e.svc.MenuCreate(ctx, &admindto.MenuCreateReq{
		Title: "未授权菜单", Type: adminmodel.MenuTypeMenu, Route: "GET /noauth",
	}); err != nil {
		t.Fatalf("创建菜单失败: %v", err)
	}

	tree, err := e.svc.BuildAuthorizedTree(ctx, func(p, m string) bool { return p == "/authz/m" && m == "GET" })
	wantErr(t, err, "")

	root := findMenuNodeByTitle(tree, "授权目录")
	if root == nil {
		t.Fatalf("授权目录应出现在授权树里: %+v", tree)
	}
	if len(root.Children) != 1 || root.Children[0].Title != "授权菜单" {
		t.Fatalf("授权树结构不符: %+v", root)
	}
	if hasMenuNodeTitle(tree, "未授权菜单") {
		t.Fatalf("未授权菜单不应出现在授权树里: %+v", tree)
	}
}

func findMenuNodeByTitle(nodes []admindto.MenuTreeNode, title string) *admindto.MenuTreeNode {
	for i := range nodes {
		if nodes[i].Title == title {
			return &nodes[i]
		}
	}
	return nil
}

func hasMenuNodeTitle(nodes []admindto.MenuTreeNode, title string) bool {
	for _, n := range nodes {
		if n.Title == title || hasMenuNodeTitle(n.Children, title) {
			return true
		}
	}
	return false
}

func TestAdminGrantTargetScope(t *testing.T) {
	x := setupWriteCase(t)
	for _, id := range []uint64{x.invisible, 777777} {
		if err := pkgcasbin.ReplaceUserPermissions(idStr(id), [][3]string{{"/api/probe", "GET", "probe"}}); err != nil {
			t.Fatal(err)
		}
		if _, err := x.env.svc.AdminMenuSave(x.userCtx, &admindto.AdminMenuSaveReq{UserID: id}); err == nil {
			t.Fatal("不应允许清空不可见管理员权限")
		}
		if perms, err := pkgcasbin.GetUserDirectPermissions(idStr(id)); err != nil || len(perms) != 1 || perms[0][2] != "probe" {
			t.Fatalf("授权被改写 %v %v", perms, err)
		}
		if _, err := x.env.svc.AdminMenuList(x.userCtx, &admindto.AdminMenuListReq{UserID: id}); err == nil {
			t.Fatal("越界菜单读取")
		}
		if _, err := x.env.svc.AdminRoleList(x.userCtx, &admindto.AdminRoleListReq{UserID: id}); err == nil {
			t.Fatal("越界角色读取")
		}
		if active, err := x.env.svc.AdminActive(x.userCtx, id); err != nil || active {
			t.Fatalf("不可见管理员应视为无效 %v %v", active, err)
		}
	}
	if _, err := x.env.svc.AdminMenuSave(x.userCtx, &admindto.AdminMenuSaveReq{UserID: x.visible}); err != nil {
		t.Fatal(err)
	}
	makeSuperAdmin(t, x.env, x.visible)
	_, err := x.env.svc.AdminMenuSave(x.userCtx, &admindto.AdminMenuSaveReq{UserID: x.visible, OperatorID: 100})
	wantErr(t, err, adminenums.ErrSuperAdminOnly)
}

func TestAdministratorRoutesRequireDataRuleContext(t *testing.T) {
	e := setupEnv(t)
	r := web.New(nil)
	r.Use(view.FailureMiddleware(func(c *web.Ctx, status int, scene string, err error) {
		if scene != "datarule" {
			t.Errorf("错误来源 %s %d %v", scene, status, err)
		}
		c.AbortWithStatus(status)
	}))
	pages := r.Group("/admin").Page()
	pages.Use(func(c *web.Ctx) { c.Set("user_id", int64(12345)); c.Next() })
	adminhttp.SetupRoutes(&platform.Platform{Router: r, BaseAPI: r.Group("/api"), API: r.Group("/api"), AdminPages: pages}, e.svc, false)
	const base = "/admin/administrators"
	cases := []struct{ method, suffix, target, action string }{
		{"GET", "", base, "GET"},
		{"GET", "/new", base + "/create", "POST"},
		{"GET", "/edit", base + "/update", "POST"},
		{"POST", "/create", base + "/create", "POST"},
		{"POST", "/update", base + "/update", "POST"},
		{"POST", "/delete", base + "/delete", "POST"},
		{"POST", "/bulk-delete", base + "/delete", "POST"},
		{"GET", "/roles/drawer", "/admin/administrators/roles/drawer", "GET"},
		{"GET", "/menus/drawer", "/admin/administrators/menus/drawer", "GET"},
	}
	for _, c := range cases {
		if err := pkgcasbin.ReplaceUserPermissions("12345", [][3]string{{c.target, c.action, "probe"}}); err != nil {
			t.Fatal(err)
		}
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, httptest.NewRequest(c.method, base+c.suffix, nil))
		if rec.Code != 503 {
			t.Fatalf("%s 缺少会话应拒绝请求，实际 %d %s", base+c.suffix, rec.Code, rec.Body.String())
		}
	}
}
