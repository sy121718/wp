package unit

import (
	"context"
	"fmt"
	"testing"

	admindto "go_wp/internal/module/admin/dto"
	adminmodel "go_wp/internal/module/admin/model"
	pkgcasbin "go_wp/pkg/casbin"
)

func installPolicyFailTrigger(t *testing.T, e *env, event, whenExpr string) {
	t.Helper()
	installFailTrigger(t, e, "sys_casbin_rule", event, whenExpr)
}

func installFailTrigger(t *testing.T, e *env, table, event, whenExpr string) {
	t.Helper()
	suffix := uniq("fault")
	fnName := "test_fail_" + suffix
	trgName := "trg_test_fail_" + suffix

	fnSQL := fmt.Sprintf("CREATE FUNCTION %s() RETURNS trigger AS $$ BEGIN RAISE EXCEPTION '故障注入：写入失败'; END $$ LANGUAGE plpgsql", fnName)
	if err := e.db.Exec(fnSQL).Error; err != nil {
		t.Fatalf("创建故障注入函数失败: %v", err)
	}
	trgSQL := fmt.Sprintf("CREATE TRIGGER %s BEFORE %s ON %s FOR EACH ROW WHEN (%s) EXECUTE FUNCTION %s()",
		trgName, event, table, whenExpr, fnName)
	if err := e.db.Exec(trgSQL).Error; err != nil {
		t.Fatalf("创建故障注入触发器失败: %v", err)
	}
	t.Cleanup(func() {
		_ = e.db.Exec(fmt.Sprintf("DROP TRIGGER IF EXISTS %s ON %s", trgName, table)).Error
		_ = e.db.Exec(fmt.Sprintf("DROP FUNCTION IF EXISTS %s()", fnName)).Error
	})
}

func TestResourceAssignedRejectsTargetChanges(t *testing.T) {
	e := setupEnv(t)
	ctx := context.Background()
	code := uniq("protected")
	id := createPerm(t, e, code, "/test/old")
	setPageRoutes(e, "/test/old", "/test/new")
	roleID := createRole(t, e, uniq("role"), "测试角色")
	_, err := e.svc.RoleMenuSave(ctx, &admindto.RoleMenuSaveReq{RoleID: roleID, MenuIDs: []uint64{id}})
	wantErr(t, err, "")
	for _, req := range []admindto.MenuUpdateReq{{ID: id, Title: "清空", Type: 2, Status: 1}, {ID: id, Title: "换目标", Type: 2, Route: "GET /test/new", Status: 1}, {ID: id, Title: "停用", Type: 2, Route: "GET /test/old", Status: 0}} {
		if err := e.svc.MenuUpdate(ctx, &req); err == nil {
			t.Fatal("已授予资源不应允许修改授权目标或停用")
		}
	}
	if err := e.svc.MenuDelete(ctx, &admindto.MenuDeleteReq{ID: id}); err == nil {
		t.Fatal("已授予资源不应允许删除")
	}
	wantErr(t, e.svc.MenuUpdate(ctx, &admindto.MenuUpdateReq{ID: id, Title: "新名称", Icon: "house", Type: 2, Route: "GET /test/old", Status: 1, IsHidden: 1}), "")
	var row adminmodel.MenuEntity
	wantErr(t, e.db.First(&row, id).Error, "")
	if row.Title != "新名称" || row.Icon != "house" || row.APIPath != "/test/old" || row.Status != 1 || row.PermissionCode == nil || *row.PermissionCode != code || row.IsHidden != 1 {
		t.Fatalf("资源修改破坏授权：%+v", row)
	}
	if got := rolePermissionCodes(t, e, roleID); !sameStrings(got, []string{code}) {
		t.Fatalf("隐藏菜单应保留授权 %v", got)
	}
}

func TestRoleUpdateG2DeleteFailureRollsBackStatus(t *testing.T) {
	e := setupEnv(t)
	ctx := context.Background()

	code := "role_txfail_" + uniq("")
	roleID := createRole(t, e, code, "故障注入角色")

	installPolicyFailTrigger(t, e, "DELETE",
		fmt.Sprintf("OLD.ptype = 'g2' AND OLD.v0 = '%s'", code))

	err := e.svc.RoleUpdate(ctx, &admindto.RoleUpdateReq{
		ID: roleID, RoleName: "改名为禁用", Status: adminmodel.RoleStatusDisabled,
	})
	wantErr(t, err, "回滚")

	var role adminmodel.RoleEntity
	if err := e.db.First(&role, roleID).Error; err != nil {
		t.Fatalf("查询角色失败: %v", err)
	}
	if role.Status != adminmodel.RoleStatusEnabled {
		t.Fatalf("g2 删除失败时角色状态应回滚为启用: got=%d", role.Status)
	}
	if role.RoleName != "故障注入角色" {
		t.Fatalf("g2 删除失败时角色名称也应回滚: got=%q", role.RoleName)
	}

	ok, err := pkgcasbin.GetEnforcer().HasNamedGroupingPolicy("g2", code, "active")
	wantErr(t, err, "")
	if !ok {
		t.Fatalf("回滚后 g2 active 应仍在")
	}
	var g2Rows int64
	if err := e.db.Table("sys_casbin_rule").
		Where("ptype = 'g2' AND v0 = ?", code).Count(&g2Rows).Error; err != nil {
		t.Fatalf("统计 g2 行失败: %v", err)
	}
	if g2Rows != 1 {
		t.Fatalf("回滚后 g2 应仍恰好一行: got=%d", g2Rows)
	}
}

func TestRoleCreateG2InsertFailureRollsBackRoleRow(t *testing.T) {
	e := setupEnv(t)
	ctx := context.Background()

	code := "role_txcreate_" + uniq("")
	installPolicyFailTrigger(t, e, "INSERT",
		fmt.Sprintf("NEW.ptype = 'g2' AND NEW.v0 = '%s'", code))

	err := e.svc.RoleCreate(ctx, &admindto.RoleCreateReq{RoleCode: code, RoleName: "半截角色"})
	wantErr(t, err, "回滚")

	var count int64
	if err := e.db.Model(&adminmodel.RoleEntity{}).Where("role_code = ?", code).Count(&count).Error; err != nil {
		t.Fatalf("统计角色失败: %v", err)
	}
	if count != 0 {
		t.Fatalf("g2 写入失败时不应留下角色行: count=%d", count)
	}
}

func TestRoleUpdateActivateExistingG2Idempotent(t *testing.T) {
	e := setupEnv(t)
	ctx := context.Background()

	code := "role_idem_" + uniq("")
	roleID := createRole(t, e, code, "错位角色")

	if err := e.db.Model(&adminmodel.RoleEntity{}).Where("id = ?", roleID).
		Update("status", adminmodel.RoleStatusDisabled).Error; err != nil {
		t.Fatalf("改写角色状态失败: %v", err)
	}

	err := e.svc.RoleUpdate(ctx, &admindto.RoleUpdateReq{
		ID: roleID, RoleName: "错位角色", Status: adminmodel.RoleStatusEnabled,
	})
	wantErr(t, err, "")

	var g2Rows int64
	if err := e.db.Table("sys_casbin_rule").
		Where("ptype = 'g2' AND v0 = ?", code).Count(&g2Rows).Error; err != nil {
		t.Fatalf("统计 g2 行失败: %v", err)
	}
	if g2Rows != 1 {
		t.Fatalf("重复启用不应产生重复 g2 行: got=%d", g2Rows)
	}
	ok, err := pkgcasbin.GetEnforcer().HasNamedGroupingPolicy("g2", code, "active")
	wantErr(t, err, "")
	if !ok {
		t.Fatalf("重新启用后 g2 active 应存在")
	}
}
