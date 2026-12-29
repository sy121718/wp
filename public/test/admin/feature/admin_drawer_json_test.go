package feature

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"testing"

	admindto "go_wp/internal/module/admin/dto"
	adminenums "go_wp/internal/module/admin/enums"
	adminhttp "go_wp/internal/module/admin/http"
	adminmodel "go_wp/internal/module/admin/model"
	adminservice "go_wp/internal/module/admin/service"
	"go_wp/internal/templates"
	"go_wp/pkg/casbin"
	"go_wp/pkg/i18n"
	"go_wp/pkg/view"
	text "go_wp/pkg/view/jet"
	"go_wp/public/test/support"

	"go_wp/pkg/web"

	"golang.org/x/net/html"
	"gorm.io/gorm"
)

// newDrawerEngine 装配真实 Service、Jet 与请求级失败出口，覆盖授权抽屉的读取和保存。
func newDrawerEngine(t *testing.T, db *gorm.DB) *web.Router {
	t.Helper()
	return newDrawerEngineWithUser(t, db, 123, nil)
}

func newDrawerEngineWithUser(t *testing.T, db *gorm.DB, userID uint64, failure error) *web.Router {
	t.Helper()
	initAdminPolicyTest(t, db)
	view.SetAdminPort(view.AdminPort{CanAccess: func(_ *web.Ctx, path, method string) bool {
		return method == "POST" && (path == "/api/admin/role/save" || path == "/api/admin/menu/save" || path == "/api/role/menu/save")
	}})
	t.Cleanup(func() { view.SetAdminPort(view.AdminPort{}) })
	var words []struct{ ItemKey, Lang, ItemValue string }
	if err := db.Table("sys_i18n").Where("status = ?", 1).Find(&words).Error; err != nil {
		t.Fatal(err)
	}
	lexicon := make(map[string]map[string]string)
	for _, word := range words {
		if lexicon[word.ItemKey] == nil {
			lexicon[word.ItemKey] = make(map[string]string)
		}
		lexicon[word.ItemKey][word.Lang] = word.ItemValue
	}
	i18n.InjectForTest(lexicon, nil)
	t.Cleanup(func() { i18n.InjectForTest(nil, nil) })
	if failure != nil {
		db = db.WithContext(t.Context())
		db.AddError(failure)
	}
	svc := adminservice.NewService(db)
	var routes []admindto.ResourceRoute
	for _, path := range []string{"/dr/lang", "/drawer/save", "/drawer/other", "/drawer/account/menu"} {
		routes = append(routes, admindto.ResourceRoute{Path: path, Method: "GET", APIPath: path, APIMethod: "GET", Navigable: true})
	}
	svc.SetResourceRoutes(routes)
	h := adminhttp.NewHandle(svc)
	engine := web.New(nil)
	engine.SetRenderer(templates.NewJetHTMLRender("../../../../internal/templates", true))
	view.InstallOnRouter(engine)
	engine.Use(view.FailureMiddleware(view.RenderFailure))
	engine.Use(view.UseSuccess(view.NewSuccessWriter()))
	engine.Use(templates.FailedRenderMiddleware(func(c *web.Ctx, err error) { view.FailScene(c, "template", err) }))
	engine.Use(func(c *web.Ctx) { text.AttachScope(c); c.Next() })
	admin := engine.Group("/admin", web.NoStore)
	admin.GET("/administrators/roles/drawer", h.AdministratorRolesDrawer).Fragment()
	admin.GET("/administrators/menus/drawer", h.AdministratorMenusDrawer).Fragment()
	admin.GET("/roles/permissions/drawer", h.RolePermissionsDrawer).Fragment()
	menus := admin.Group("/menus")
	menus.GET("", h.MenusPage).Page()
	menus.GET("/new", h.MenusNewDrawer).Fragment()
	menus.GET("/edit", h.MenusEditDrawer).Fragment()
	if err := admin.BindViews(); err != nil {
		t.Fatal(err)
	}

	setUser := func(c *web.Ctx) { c.Set("user_id", int64(userID)); c.Next() }
	engine.Group("").SuccessFragment().POST("/api/role/menu/save", setUser, h.RoleMenuSave)
	engine.Group("").SuccessFragment().POST("/api/admin/role/save", setUser, h.AdminRoleSave)
	engine.Group("").SuccessFragment().POST("/api/admin/menu/save", setUser, h.AdminMenuSave)
	return engine
}

func fetchDrawer(t *testing.T, engine *web.Router, path string, lang string) (int, []byte) {
	t.Helper()
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, path, nil)
	// 客户端 Accept 不得改变端点声明的 HTML 协议。
	req.Header.Set("Accept", "application/json")
	if lang != "" {
		req.Header.Set("Accept-Language", lang)
	}
	engine.ServeHTTP(rec, req)
	if !strings.HasPrefix(rec.Header().Get("Content-Type"), "text/html") || rec.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("抽屉必须返回不可缓存的 HTML: %d %v %s", rec.Code, rec.Header(), rec.Body.String())
	}
	return rec.Code, rec.Body.Bytes()
}

// drawerCheckboxChecked 解析实际 HTML 控件，不依赖属性顺序或服务端展示对象。
func drawerCheckboxChecked(t *testing.T, body, name, value string) bool {
	t.Helper()
	z := html.NewTokenizer(strings.NewReader(body))
	for {
		switch z.Next() {
		case html.ErrorToken:
			t.Fatalf("缺少 checkbox %s=%s: %s", name, value, body)
			return false
		case html.StartTagToken, html.SelfClosingTagToken:
			token := z.Token()
			if token.Data != "input" {
				continue
			}
			attrs := make(map[string]string)
			for _, attr := range token.Attr {
				attrs[attr.Key] = attr.Val
			}
			if attrs["type"] == "checkbox" && attrs["name"] == name && attrs["value"] == value {
				_, checked := attrs["checked"]
				return checked
			}
		}
	}
}

func TestAdminDrawerGetReturnsHTMLForms(t *testing.T) {
	db := support.NewMigratedPGTestDB(t)
	engine := newDrawerEngine(t, db)
	role := &adminmodel.RoleEntity{RoleCode: "dr_role", RoleName: "抽屉角色", IsSystem: 0}
	// 系统数据已有超管；这里的账号只是抽屉的目标行，普通管理员即可。
	account := &adminmodel.AdminEntity{Username: "dr_admin", Password: "x", Status: adminmodel.AdminStatusActive}
	for _, entity := range []any{role, account} {
		if err := db.Create(entity).Error; err != nil {
			t.Fatal(err)
		}
	}
	for _, tc := range []struct{ name, path, endpoint, idName, id string }{
		{"管理员角色", "/admin/administrators/roles/drawer?user_id=" + itoa(account.ID), "/api/admin/role/save", "user_id", itoa(account.ID)},
		{"管理员菜单", "/admin/administrators/menus/drawer?user_id=" + itoa(account.ID), "/api/admin/menu/save", "user_id", itoa(account.ID)},
		{"角色权限", "/admin/roles/permissions/drawer?role_id=" + itoa(role.ID), "/api/role/menu/save", "role_id", itoa(role.ID)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			code, body := fetchDrawer(t, engine, tc.path, "zh-CN")
			if code != http.StatusOK {
				t.Fatalf("GET 应 200，实际 %d: %s", code, body)
			}
			for _, want := range []string{"<form data-drawer-fragment", `data-write-target="result"`, `action="` + tc.endpoint + `"`, `name="` + tc.idName + `" value="` + tc.id + `"`, "</form>", "data-write-status"} {
				if !strings.Contains(string(body), want) {
					t.Fatalf("Jet 表单缺少 %q: %s", want, body)
				}
			}
			if strings.Contains(string(body), "data-bind") || strings.Contains(string(body), "<html") {
				t.Fatalf("抽屉不得带旧回填或整页: %s", body)
			}
		})
	}
}

func TestAdminDrawerGetFollowsRequestLanguage(t *testing.T) {
	db := support.NewMigratedPGTestDB(t)
	engine := newDrawerEngine(t, db)
	view.SetAdminPort(view.AdminPort{})
	role := &adminmodel.RoleEntity{RoleCode: "dr_role_lang", RoleName: "语言角色", IsSystem: 0}
	menu := drawerResource("语言菜单", "dr.perm.lang", "/dr/lang")
	for _, entity := range []any{role, &menu} {
		if err := db.Create(entity).Error; err != nil {
			t.Fatal(err)
		}
	}
	if err := db.Create(&casbin.CasbinRule{Ptype: "p", V0: role.RoleCode, V1: menu.APIPath, V2: menu.APIMethod, V3: *menu.PermissionCode}).Error; err != nil {
		t.Fatal(err)
	}
	if err := casbin.ReloadPolicy(); err != nil {
		t.Fatal(err)
	}
	path := "/admin/roles/permissions/drawer?role_id=" + itoa(role.ID)
	var first []byte
	for _, lang := range []string{"zh-CN", "en-US", "zh-CN"} {
		var want string
		if err := db.Table("sys_i18n").Select("item_value").Where("item_key = ? AND lang = ?", "rolePermPhFind", lang).Scan(&want).Error; err != nil {
			t.Fatal(err)
		}
		code, body := fetchDrawer(t, engine, path, lang)
		if code != http.StatusOK || want == "" || !strings.Contains(string(body), want) || strings.Contains(string(body), "<form") || !strings.Contains(string(body), "data-drawer-readonly") {
			t.Fatalf("lang=%s status=%d want=%q body=%s", lang, code, want, body)
		}
		if !drawerCheckboxChecked(t, string(body), "menu_ids", itoa(menu.ID)) || !strings.Contains(string(body), menu.Title) || strings.Contains(string(body), *menu.PermissionCode) || !strings.Contains(string(body), menu.Path) {
			t.Fatalf("切换语言改变业务事实: %s", body)
		}
		if first == nil {
			first = body
		} else if (string(first) == string(body)) != (lang == "zh-CN") {
			t.Fatalf("语言未切换或跨请求污染: lang=%s body=%s", lang, body)
		}
	}
}

func TestAdminDrawerGetFailureIsHTML(t *testing.T) {
	db := support.NewMigratedPGTestDB(t)
	engine := newDrawerEngine(t, db)
	code, body := fetchDrawer(t, engine, "/admin/roles/permissions/drawer?role_id=999999", "zh-CN")
	if code != http.StatusNotFound || !strings.Contains(string(body), "data-ui-error") || strings.Contains(string(body), "<form") {
		t.Fatalf("不存在的角色须返回 404 错误片段: %d %s", code, body)
	}
}

func itoa(id uint64) string {
	return strconv.FormatUint(id, 10)
}

func TestAdminDrawerFailureFollowsWordLibrary(t *testing.T) {
	db := support.NewMigratedPGTestDB(t)
	engine := newDrawerEngine(t, db)
	var previous string
	for _, lang := range []string{"zh-CN", "en-US", "zh-CN"} {
		var want string
		if err := db.Table("sys_i18n").Select("item_value").Where("item_key = ? AND lang = ?", adminenums.ErrRoleNotFound, lang).Scan(&want).Error; err != nil {
			t.Fatal(err)
		}
		code, body := fetchDrawer(t, engine, "/admin/roles/permissions/drawer?role_id=999999999", lang)
		if want == "" || code != http.StatusNotFound || !strings.Contains(string(body), want) || !strings.Contains(string(body), "data-ui-error") {
			t.Fatalf("lang=%s status=%d want=%q body=%s", lang, code, want, body)
		}
		if lang == "en-US" && string(body) == previous {
			t.Fatal("中英文错误文案未隔离")
		}
		previous = string(body)
	}
}

func TestAdminDrawerSaveThenGetUsesPersistedPermissions(t *testing.T) {
	db := support.NewMigratedPGTestDB(t)
	engine := newDrawerEngine(t, db)
	role := adminmodel.RoleEntity{RoleCode: "drawer_save", RoleName: "抽屉保存"}
	menu := drawerResource("保存菜单", "drawer.save", "/drawer/save")
	other := drawerResource("其他资源", "drawer.other", "/drawer/other")
	for _, entity := range []any{&role, &menu, &other} {
		if err := db.Create(entity).Error; err != nil {
			t.Fatal(err)
		}
	}
	for _, selected := range []bool{true, false} {
		form := url.Values{"role_id": {itoa(role.ID)}}
		if selected {
			form.Add("menu_ids", itoa(menu.ID))
		}
		rec := postRolePermissions(t, engine, form, true)
		assertRolePermissionsHTML(t, rec, http.StatusOK)
		var count int64
		if err := db.Model(&casbin.CasbinRule{}).Where("ptype = ? AND v0 = ? AND v3 = ?", "p", role.RoleCode, "drawer.save").Count(&count).Error; err != nil {
			t.Fatal(err)
		}
		if (count == 1) != selected {
			t.Fatalf("策略持久化错误: selected=%v count=%d", selected, count)
		}
		code, body := fetchDrawer(t, engine, "/admin/roles/permissions/drawer?role_id="+itoa(role.ID), "en-US")
		if code != http.StatusOK || drawerCheckboxChecked(t, string(body), "menu_ids", itoa(menu.ID)) != selected {
			t.Fatalf("保存后 Jet 勾选未更新: selected=%v status=%d body=%s", selected, code, body)
		}
	}
}

func TestAdminAccountDrawerFormSaveThenClear(t *testing.T) {
	db := support.NewMigratedPGTestDB(t)
	engine := newDrawerEngine(t, db)
	account := adminmodel.AdminEntity{Username: "drawer_form_account", Password: "x", Status: 1}
	role := adminmodel.RoleEntity{RoleCode: "drawer_form_role", RoleName: "角色", Status: 1}
	menu := drawerResource("菜单", "drawer.account.menu", "/drawer/account/menu")
	for _, entity := range []any{&account, &role, &menu} {
		if err := db.Create(entity).Error; err != nil {
			t.Fatal(err)
		}
	}
	for _, tc := range []struct{ name, endpoint, field, value, drawer string }{
		{"role", "/api/admin/role/save", "role_codes", role.RoleCode, "/admin/administrators/roles/drawer"},
		{"menu", "/api/admin/menu/save", "menu_ids", itoa(menu.ID), "/admin/administrators/menus/drawer"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			for _, selected := range []bool{true, false} {
				form := url.Values{"user_id": {itoa(account.ID)}}
				if selected {
					form.Add(tc.field, tc.value)
				}
				req := httptest.NewRequest(http.MethodPost, tc.endpoint, strings.NewReader(form.Encode()))
				req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
				rec := httptest.NewRecorder()
				engine.ServeHTTP(rec, req)
				assertRolePermissionsHTML(t, rec, http.StatusOK)
				code, body := fetchDrawer(t, engine, tc.drawer+"?user_id="+itoa(account.ID), "en-US")
				if code != http.StatusOK || drawerCheckboxChecked(t, string(body), tc.field, tc.value) != selected {
					t.Fatalf("保存或清空未反映到 Jet 控件: selected=%v status=%d body=%s", selected, code, body)
				}
			}
		})
	}
}

func drawerResource(title, code, path string) adminmodel.MenuEntity {
	return adminmodel.MenuEntity{Title: title, Type: adminmodel.MenuTypeMenu, Status: 1, PermissionCode: &code, Module: "admin", Path: path, Method: "GET", APIPath: path, APIMethod: "GET"}
}

// 解析浏览器看到的选项，不依赖 Jet 展开后属性之间的空白和顺序。
func hasDrawerParent(t *testing.T, body string, parent adminmodel.MenuEntity) bool {
	t.Helper()
	root, err := html.Parse(strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	for n := range root.Descendants() {
		if n.Data != "option" || n.Parent == nil || n.Parent.Data != "select" || n.FirstChild == nil {
			continue
		}
		attrs := map[string]string{}
		for _, a := range n.Attr {
			attrs[a.Key] = a.Val
		}
		if _, disabled := attrs["disabled"]; disabled || attrs["value"] != itoa(parent.ID) || attrs["data-type"] != "" || strings.TrimSpace(n.FirstChild.Data) != parent.Title {
			continue
		}
		for _, a := range n.Parent.Attr {
			if a.Key == "name" && a.Val == "parent_id" {
				return true
			}
		}
	}
	return false
}

// 验证真实 DTO、Jet 与抽屉协议之间的路由值，防止把授权码或自由路径输入框重新交给浏览器。
func TestAdminResourceDrawerUsesRegisteredRoutes(t *testing.T) {
	db := support.NewMigratedPGTestDB(t)
	engine := newDrawerEngine(t, db)
	row := drawerResource("资源回显", "drawer.choice", "/drawer/save")
	if err := db.Create(&row).Error; err != nil {
		t.Fatal(err)
	}
	gone := drawerResource("失效入口", "drawer.gone", "/drawer/not-registered")
	blankRoute := adminmodel.MenuEntity{Title: "内部标题", Type: adminmodel.MenuTypeMenu, Status: 1}
	blankLink := adminmodel.MenuEntity{Title: "外链标题", Type: adminmodel.MenuTypeExternal, Status: 1}
	for _, e := range []*adminmodel.MenuEntity{&gone, &blankRoute, &blankLink} {
		if err := db.Create(e).Error; err != nil {
			t.Fatal(err)
		}
	}
	for _, tc := range []struct{ path, want string }{
		{"/admin/menus/new", `<option value="">不跳转</option>`},
		{"/admin/menus/edit?id=" + itoa(gone.ID), `value="GET /drawer/not-registered" selected`},
		{"/admin/menus/edit?id=" + itoa(blankRoute.ID), `value="2" selected>内部路由`},
		{"/admin/menus/edit?id=" + itoa(blankLink.ID), `value="5" selected>外链`},
		{"/admin/menus/edit?id=" + itoa(row.ID), `value="GET /drawer/save" selected`},
	} {
		code, body := fetchDrawer(t, engine, tc.path, "zh-CN")
		html := string(body)
		if tc.path == "/admin/menus/new" {
			for _, parent := range []adminmodel.MenuEntity{blankRoute, blankLink} {
				if !hasDrawerParent(t, html, parent) {
					t.Fatalf("空地址资源未作为可选上级呈现 %s", parent.Title)
				}
			}
		}
		if !strings.Contains(html, "地址留空") || strings.Contains(html, `form-label req" for="resource-`) || strings.Contains(html, `type="url" required`) || strings.Contains(html, `name="route" class="form-select" required`) {
			t.Fatalf("输入框未声明为可选 %s", tc.path)
		}
		if code != http.StatusOK || !strings.Contains(html, tc.want) || !strings.Contains(html, `name="external_url"`) || strings.Contains(html, `name="path"`) || strings.Contains(html, *row.PermissionCode) || strings.Contains(html, `name="permission_codes"`) {
			t.Fatalf("资源抽屉状态或可编辑字段异常 %s %d %s", tc.path, code, html)
		}
	}
}
