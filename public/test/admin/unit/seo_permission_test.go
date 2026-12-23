package unit

import (
	"context"
	"slices"
	"testing"

	admindto "go_wp/internal/module/admin/dto"
	adminmodel "go_wp/internal/module/admin/model"
	pkgcasbin "go_wp/pkg/casbin"
)

func TestSEOAuditIndependentGrant(t *testing.T) {
	e := setupEnv(t)
	ctx := context.Background()
	roleCode := "seo_" + uniq("")
	id := createRole(t, e, roleCode, "体检角色")
	var scope string
	wantErr(t, e.db.Raw("SELECT v3 FROM sys_casbin_rule WHERE ptype = 'p' AND v0='1' AND v1='/api/v1/seo/audit' AND v2='GET'").Scan(&scope).Error, "")
	if scope != "seo:audit" {
		t.Fatalf("OpenAPI scope 被改变 %q", scope)
	}
	tree, err := e.svc.RolePermissionTree(ctx, id)
	wantErr(t, err, "")
	var page, button adminmodel.MenuEntity
	wantErr(t, e.db.Where("path = ?", "/admin/seo").First(&page).Error, "")
	wantErr(t, e.db.Where("parent_id = ? AND permission_code = ?", page.ID, "publication:seo_audit").First(&button).Error, "")
	if button.Type != adminmodel.MenuTypeMenu || findMenuNodeID(tree.Tree, button.ID) == nil {
		t.Fatal("角色权限树缺少单独的体检按钮")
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
		if slices.Contains(perms, [3]string{"/api/seo/audit", "POST", "seo:audit"}) == tc.write || slices.Contains(perms, [3]string{"/api/publication/seo-audit", "POST", "publication:seo_audit"}) != tc.write {
			t.Fatalf("授权不一致 %v", perms)
		}
	}
}
