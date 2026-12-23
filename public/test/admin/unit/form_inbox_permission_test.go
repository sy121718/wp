package unit

import (
	"context"
	"slices"
	"testing"

	admindto "go_wp/internal/module/admin/dto"
	adminmodel "go_wp/internal/module/admin/model"
	pkgcasbin "go_wp/pkg/casbin"
)

func TestFormInboxStatusIndependentGrant(t *testing.T) {
	e := setupEnv(t)
	ctx := context.Background()
	roleCode := "inbox_" + uniq("")
	id := createRole(t, e, roleCode, "收件角色")
	tree, err := e.svc.RolePermissionTree(ctx, id)
	wantErr(t, err, "")
	var page, button adminmodel.MenuEntity
	wantErr(t, e.db.Where("permission_code IS NOT NULL AND path = ?", "/admin/pages/form-inbox").First(&page).Error, "")
	wantErr(t, e.db.Where("parent_id = ? AND permission_code = ?", page.ID, "page:form_inbox_status").First(&button).Error, "")
	if button.Type != adminmodel.MenuTypeMenu || findMenuNodeID(tree.Tree, button.ID) == nil {
		t.Fatal("角色权限树缺少单独的收件状态按钮")
	}
	for _, tc := range []struct {
		selection uint64
		write     bool
	}{{page.ID, false}, {button.ID, true}, {page.ID, false}} {
		_, err := e.svc.RoleMenuSave(ctx, &admindto.RoleMenuSaveReq{RoleID: id, MenuIDs: []uint64{tc.selection}})
		wantErr(t, err, "")
		tree, err := e.svc.RolePermissionTree(ctx, id)
		wantErr(t, err, "")
		if slices.Contains(tree.MenuIDs, page.ID) == tc.write || slices.Contains(tree.MenuIDs, button.ID) != tc.write {
			t.Fatalf("授权回显与选项不一致 %v", tree.MenuIDs)
		}
		perms, err := pkgcasbin.GetRolePermissions(roleCode)
		wantErr(t, err, "")
		if slices.Contains(perms, [3]string{"/admin/pages/form-inbox", "GET", "page:form_inbox"}) == tc.write || slices.Contains(perms, [3]string{"/admin/pages/form-inbox/status", "POST", "page:form_inbox_status"}) != tc.write {
			t.Fatalf("授权不一致 %v", perms)
		}
	}
}
