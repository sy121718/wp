package feature

import (
	"errors"
	adminmodel "go_wp/internal/module/admin/model"
	"go_wp/pkg/casbin"
	"go_wp/public/test/support"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strings"
	"testing"

	"go_wp/pkg/web"
)

var (
	errFakeRoleNotFound = errors.New("role permissions tree: relation does not exist")
	errFakeRoleSave     = errors.New("role menu save: duplicate key value violates unique constraint")
)

func newAdminRolePermissionsEngine(t *testing.T, userID uint64, failure error) *web.Router {
	t.Helper()
	db := support.NewMigratedPGTestDB(t)
	if err := db.Where("id > 0").Delete(&adminmodel.MenuEntity{}).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Where("id = ?", 7).Delete(&adminmodel.RoleEntity{}).Error; err != nil {
		t.Fatal(err)
	}
	role := adminmodel.RoleEntity{ID: 7, RoleCode: "drawer_editor", RoleName: "编辑"}
	if err := db.Create(&role).Error; err != nil {
		t.Fatal(err)
	}
	menus := []adminmodel.MenuEntity{
		{ID: 1, Title: "内容", Type: adminmodel.MenuTypeDirectory, Status: 1, Module: "admin"},
		drawerResource("文章", "drawer.read", "/admin/articles"),
		drawerResource("删除文章", "drawer.delete", "/api/articles/delete"),
		drawerResource("分类", "drawer.category", "/admin/categories"),
	}
	for i := 1; i < len(menus); i++ {
		menus[i].ID = uint64(i + 1)
		menus[i].ParentID = 1
	}
	menus[2].ParentID = 2
	menus[2].Method, menus[2].APIMethod = "POST", "POST"
	for _, m := range menus {
		if err := db.Create(&m).Error; err != nil {
			t.Fatal(err)
		}
	}
	for _, m := range menus[1:3] {
		if err := db.Create(&casbin.CasbinRule{Ptype: "p", V0: role.RoleCode, V1: m.APIPath, V2: m.APIMethod, V3: *m.PermissionCode}).Error; err != nil {
			t.Fatal(err)
		}
	}
	return newDrawerEngineWithUser(t, db, userID, failure)
}

func assertRolePermissionsSaved(t *testing.T, want ...string) {
	t.Helper()
	permissions, err := casbin.GetRolePermissions("drawer_editor")
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, p := range permissions {
		got = append(got, p[2])
	}
	slices.Sort(got)
	if !slices.Equal(got, want) {
		t.Fatalf("实际角色权限 %v，期望 %v", got, want)
	}
}

func fetchRolePermissionsDrawer(t *testing.T, engine *web.Router, path string) (int, string) {
	t.Helper()
	req := httptest.NewRequest(http.MethodGet, path, nil)
	recorder := httptest.NewRecorder()
	engine.ServeHTTP(recorder, req)
	return recorder.Code, recorder.Body.String()
}

func postRolePermissions(t *testing.T, engine *web.Router, form url.Values, hx bool) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(http.MethodPost, "/api/role/menu/save", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	if hx {
		req.Header.Set("HX-Request", "true")
	}
	recorder := httptest.NewRecorder()
	engine.ServeHTTP(recorder, req)
	return recorder
}

func TestAdminRolePermissionsDrawerRendersCheckedNodes(t *testing.T) {
	engine := newAdminRolePermissionsEngine(t, 123, nil)
	code, body := fetchRolePermissionsDrawer(t, engine, "/admin/roles/permissions/drawer?role_id=7")
	if code != http.StatusOK || !strings.Contains(body, `data-drawer-fragment`) || strings.Count(body, `data-perm-node`) != 3 || strings.Contains(body, `name="menu_ids" value="1"`) {
		t.Fatalf("Jet 权限树错误: status=%d body=%s", code, body)
	}
	for _, id := range []uint64{2, 3, 4} {
		if got := drawerCheckboxChecked(t, body, "menu_ids", itoa(id)); got != (id <= 3) {
			t.Fatalf("节点 %d 勾选错误: %v", id, got)
		}
	}
	// 缩进不再写内联 padding，由 CSS 按 data-depth 取值（data-* + attr()，无 style 属性）：
	for _, want := range []string{`data-id="3" data-parent="2" data-depth="3"`, "POST /api/articles/delete"} {
		if !strings.Contains(body, want) {
			t.Fatalf("权限树缺少父级、权限或缩进 %q: %s", want, body)
		}
	}
}

func TestAdminRolePermissionsDrawerNoStore(t *testing.T) {
	engine := newAdminRolePermissionsEngine(t, 123, nil)
	req := httptest.NewRequest(http.MethodGet, "/admin/roles/permissions/drawer?role_id=7", nil)
	recorder := httptest.NewRecorder()
	engine.ServeHTTP(recorder, req)
	if got := recorder.Header().Get("Cache-Control"); got != "no-store" {
		t.Fatalf("片段必须 no-store，实际 %q", got)
	}
}

func TestAdminRolePermissionsDrawerRejectsMissingRoleID(t *testing.T) {
	engine := newAdminRolePermissionsEngine(t, 123, nil)
	code, body := fetchRolePermissionsDrawer(t, engine, "/admin/roles/permissions/drawer")
	if code != http.StatusBadRequest || !strings.Contains(body, "data-ui-error") || strings.Contains(body, "<form") {
		t.Fatalf("参数错误须返回 400 Jet 错误片段: %d %s", code, body)
	}
}

func TestAdminRolePermissionsDrawerInfrastructureFailure(t *testing.T) {
	engine := newAdminRolePermissionsEngine(t, 123, errFakeRoleNotFound)
	code, body := fetchRolePermissionsDrawer(t, engine, "/admin/roles/permissions/drawer?role_id=7")
	if code != http.StatusInternalServerError || !strings.Contains(body, "data-ui-error") || strings.Contains(body, errFakeRoleNotFound.Error()) {
		t.Fatalf("基础设施错误须脱敏且返回 HTML 500: %d %s", code, body)
	}
}

func assertRolePermissionsHTML(t *testing.T, rec *httptest.ResponseRecorder, status int) string {
	t.Helper()
	body := rec.Body.String()
	if rec.Code != status || !strings.HasPrefix(rec.Header().Get("Content-Type"), "text/html") {
		t.Fatalf("期望 HTML %d，实际 %d: %s", status, rec.Code, body)
	}
	if rec.Header().Get("Location") != "" || rec.Header().Get("HX-Redirect") != "" {
		t.Fatal("写响应不应导航")
	}
	for _, raw := range []string{"<form", "<html", "data-jump-state", "duplicate key", "relation does not exist", "SQLSTATE"} {
		if strings.Contains(body, raw) {
			t.Fatalf("响应包含表单、整页或内部错误 %q: %s", raw, body)
		}
	}
	marker := `role="status"`
	if status >= 400 {
		marker = "data-ui-error"
	}
	if !strings.Contains(body, marker) || (status >= 400 && strings.Contains(body, `role="status"`)) {
		t.Fatalf("HTML 结果标记不符: %s", body)
	}
	return body
}

func TestAdminRolePermissionsSaveParsesMenuIDs(t *testing.T) {
	engine := newAdminRolePermissionsEngine(t, 123, nil)
	rec := postRolePermissions(t, engine, url.Values{"role_id": {"7"}, "menu_ids": {"3", "3", "4"}, "operator_id": {"999"}, "OperatorID": {"999"}}, false)
	assertRolePermissionsHTML(t, rec, http.StatusOK)
	assertRolePermissionsSaved(t, "drawer.category", "drawer.delete")
}

func TestAdminRolePermissionsSaveUsesSessionOperator(t *testing.T) {
	// 全选意味着授予所有权限，只有会话里的超管能通过服务的写入校验。
	engine := newAdminRolePermissionsEngine(t, 1, nil)
	form := url.Values{"role_id": {"7"}, "menu_ids": {"2", "3", "4"}, "operator_id": {"999"}, "OperatorID": {"999"}}
	assertRolePermissionsHTML(t, postRolePermissions(t, engine, form, false), http.StatusOK)
	assertRolePermissionsSaved(t, "drawer.category", "drawer.delete", "drawer.read")
}

func TestAdminRolePermissionsSaveEmptySelectionIsSubmitted(t *testing.T) {
	engine := newAdminRolePermissionsEngine(t, 123, nil)
	assertRolePermissionsHTML(t, postRolePermissions(t, engine, url.Values{"role_id": {"7"}}, false), http.StatusOK)
	assertRolePermissionsSaved(t)
}

func TestAdminRolePermissionsSaveRejectsInvalidInput(t *testing.T) {
	for _, tt := range []struct {
		name string
		form url.Values
	}{
		{"缺角色", url.Values{"menu_ids": {"3"}}},
		{"非数字菜单", url.Values{"role_id": {"7"}, "menu_ids": {"abc"}}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			engine := newAdminRolePermissionsEngine(t, 123, nil)
			for _, hx := range []bool{false, true} {
				assertRolePermissionsHTML(t, postRolePermissions(t, engine, tt.form, hx), http.StatusBadRequest)
			}
			assertRolePermissionsSaved(t, "drawer.delete", "drawer.read")
		})
	}
}

func TestAdminRolePermissionsSaveFailureIsHTML(t *testing.T) {
	engine := newAdminRolePermissionsEngine(t, 123, errFakeRoleSave)
	form := url.Values{"role_id": {"7"}, "menu_ids": {"1", "2", "3", "4"}}
	assertRolePermissionsHTML(t, postRolePermissions(t, engine, form, true), http.StatusInternalServerError)
	assertRolePermissionsSaved(t, "drawer.delete", "drawer.read")
}

func TestAdminRolePermissionsSaveRejectsJSONAndQueryFallback(t *testing.T) {
	engine := newAdminRolePermissionsEngine(t, 123, nil)
	for _, input := range []struct{ contentType, body string }{
		{"application/json", `{"role_id":7,"menu_ids":[1,2,3],"operator_id":999}`},
		{"application/x-www-form-urlencoded", "menu_ids=3&OperatorID=999"},
	} {
		req := httptest.NewRequest(http.MethodPost, "/api/role/menu/save?role_id=7", strings.NewReader(input.body))
		req.Header.Set("Content-Type", input.contentType)
		rec := httptest.NewRecorder()
		engine.ServeHTTP(rec, req)
		assertRolePermissionsHTML(t, rec, http.StatusBadRequest)
	}
	assertRolePermissionsSaved(t, "drawer.delete", "drawer.read")
}

func TestAdminRolePermissionsSaveRequiresSessionIdentity(t *testing.T) {
	engine := newAdminRolePermissionsEngine(t, 0, nil)
	assertRolePermissionsHTML(t, postRolePermissions(t, engine, url.Values{"role_id": {"7"}, "operator_id": {"999"}, "OperatorID": {"999"}}, false), http.StatusUnauthorized)
	assertRolePermissionsSaved(t, "drawer.delete", "drawer.read")
}
