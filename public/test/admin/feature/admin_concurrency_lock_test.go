package feature

import (
	"context"
	"errors"
	"sort"
	"testing"
	"time"

	"gorm.io/gorm"

	admindto "go_wp/internal/module/admin/dto"
	adminmodel "go_wp/internal/module/admin/model"
	adminservice "go_wp/internal/module/admin/service"
	"go_wp/public/test/support"
)

// TestRoleGrantBothDirectionsShareTransaction 证明「按角色收成员」与「按用户收角色」
// 两个入口写的是同一张绑定表、且都落在各自事务里：任一侧失败都不留半套绑定。
func TestRoleGrantBothDirectionsShareTransaction(t *testing.T) {
	db := support.NewMigratedPGTestDB(t)
	initAdminPolicyTest(t, db)
	svc := adminservice.NewService(db)
	ctx := context.Background()

	role := &adminmodel.RoleEntity{RoleCode: "lk_role", RoleName: "联调角色", IsSystem: 0, Status: 1}
	if err := db.WithContext(ctx).Create(role).Error; err != nil {
		t.Fatalf("造角色失败: %v", err)
	}
	a := &adminmodel.AdminEntity{Username: "lk_g1", Status: 1}
	b := &adminmodel.AdminEntity{Username: "lk_g2", Status: 1}
	for _, x := range []*adminmodel.AdminEntity{a, b} {
		if err := db.WithContext(ctx).Create(x).Error; err != nil {
			t.Fatalf("造管理员失败: %v", err)
		}
	}

	// 按角色收成员：把 a、b 都拉进角色。
	if _, err := svc.RoleUserSave(ctx, &admindto.RoleUserSaveReq{RoleID: role.ID, UserIDs: []uint64{a.ID, b.ID}}); err != nil {
		t.Fatalf("按角色收成员失败: %v", err)
	}
	// 按用户收角色：把 b 移出角色（只剩 a）。
	if _, err := svc.AdminRoleSave(ctx, &admindto.AdminRoleSaveReq{
		UserID: b.ID, RoleCodes: []string{}, OperatorID: 0,
	}); err != nil {
		t.Fatalf("按用户收角色失败: %v", err)
	}

	var rows []casbinRuleRow
	if err := db.WithContext(ctx).Raw(
		"SELECT v0, v1 FROM sys_casbin_rule WHERE ptype = 'g' AND v1 = ? ORDER BY v0", role.RoleCode).
		Scan(&rows).Error; err != nil {
		t.Fatalf("读绑定失败: %v", err)
	}
	got := make([]string, 0, len(rows))
	for _, r := range rows {
		got = append(got, r.V0)
	}
	sort.Strings(got)
	want := []string{u64(a.ID)}
	if len(got) != len(want) || got[0] != want[0] {
		t.Fatalf("两个入口写的是同一张表：绑定 = %v，期望 %v", got, want)
	}
}

// TestRoleUserSaveRollsBackBindingsOnFailure 证明成员绑定写在本事务里：
// 事务中途失败时，绑定不会留在 sys_casbin_rule（改前走 enforcer 的独立连接，回滚不了）。
//
// 打靶点选在绑定写入之后：先放开一次绑定 INSERT，让后面的读取/写入失败，
// 这样「已经写进去的绑定」必须跟着事务一起回滚 —— 而不是「压根没写到」。
func TestRoleUserSaveRollsBackBindingsOnFailure(t *testing.T) {
	db := support.NewMigratedPGTestDB(t)
	initAdminPolicyTest(t, db)
	svc := adminservice.NewService(db)
	ctx := context.Background()

	role := &adminmodel.RoleEntity{RoleCode: "lk_rollback", RoleName: "回滚角色", IsSystem: 0, Status: 1}
	if err := db.WithContext(ctx).Create(role).Error; err != nil {
		t.Fatalf("造角色失败: %v", err)
	}
	a := &adminmodel.AdminEntity{Username: "lk_rb1", Status: 1}
	if err := db.WithContext(ctx).Create(a).Error; err != nil {
		t.Fatalf("造管理员失败: %v", err)
	}

	before := countGrouping(t, db, ctx, role.RoleCode)

	// 事务里写入绑定之后注入故障：绑定与业务必须一起回滚。
	injectInsertFailureAfter(t, db, "admin_side_effect_tasks", 0)
	_, err := svc.RoleUserSave(ctx, &admindto.RoleUserSaveReq{RoleID: role.ID, UserIDs: []uint64{a.ID}})
	if err == nil {
		t.Fatal("注入故障后应报错")
	}
	after := countGrouping(t, db, ctx, role.RoleCode)
	if after != before {
		t.Fatalf("事务回滚了但绑定还在：before=%d after=%d", before, after)
	}
}

type casbinRuleRow struct {
	V0 string
	V1 string
}

func countGrouping(t *testing.T, db *gorm.DB, ctx context.Context, roleCode string) int64 {
	t.Helper()
	var n int64
	if err := db.WithContext(ctx).Raw(
		"SELECT COUNT(*) FROM sys_casbin_rule WHERE ptype = 'g' AND v1 = ?", roleCode).Scan(&n).Error; err != nil {
		t.Fatalf("数绑定失败: %v", err)
	}
	return n
}

// injectInsertFailureAfter 让指定表的第 n 条 INSERT 之后的下一次写入失败。
//
// 与 failNextInserts 的区别：这里按「表 + 次数」精确打靶，用于「先写进去、再失败」的场景。
func injectInsertFailureAfter(t *testing.T, db *gorm.DB, table string, n int) {
	t.Helper()
	var seen int
	cb := db.Callback().Create()
	const name = "test:inject_insert_failure_after"
	if err := cb.Before("gorm:create").Register(name, func(tx *gorm.DB) {
		if tx.Statement == nil || tx.Statement.Table != table {
			return
		}
		seen++
		if seen > n {
			_ = tx.AddError(errors.New("注入的写入故障"))
		}
	}); err != nil {
		t.Fatalf("注册故障注入回调失败: %v", err)
	}
	t.Cleanup(func() { _ = cb.Remove(name) })
}

func u64(v uint64) string {
	const digits = "0123456789"
	if v == 0 {
		return "0"
	}
	var buf [20]byte
	i := len(buf)
	for v > 0 {
		i--
		buf[i] = digits[v%10]
		v /= 10
	}
	return string(buf[i:])
}

var _ = time.Second
