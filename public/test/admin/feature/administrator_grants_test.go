package feature

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"go_wp/pkg/casbin"
	"go_wp/public/test/support"
)

func TestMoveAdministratorGrants(t *testing.T) {
	db := support.NewMigratedPGTestDB(t)
	script, err := os.ReadFile(filepath.Join(support.RepoRoot(t), "scripts/move-administrator-grants.sql"))
	if err != nil {
		t.Fatal(err)
	}
	exec := func(sql string, args ...any) {
		t.Helper()
		if err := db.Exec(sql, args...).Error; err != nil {
			t.Fatal(err)
		}
	}
	// 比较整表，覆盖主键、权限码、个性化字段、独立详情授权及 g/g2 绑定。
	snapshot := func() string {
		t.Helper()
		var s string
		if err := db.Raw(`SELECT jsonb_build_array(
			(SELECT jsonb_agg(r ORDER BY id) FROM sys_resource r),
			(SELECT jsonb_agg(c ORDER BY id) FROM sys_casbin_rule c))::text`).Scan(&s).Error; err != nil {
			t.Fatal(err)
		}
		return s
	}

	const page = "/admin/administrators"
	exec(`UPDATE sys_resource SET title = '我的管理员' WHERE permission_code = 'admin:list'`)
	exec(`INSERT INTO sys_resource (title, path, method, api_path, api_method) VALUES
		('邀请', '/admin/administrators/new', 'GET', '/admin/administrators/create', 'POST')`)
	exec(`INSERT INTO sys_casbin_rule (ptype,v0,v1,v2,v3) VALUES
		('g','operator','editor',NULL,NULL), ('g2','editor','active',NULL,NULL),
		('p','editor','/admin/administrators/update','POST','admin:edit'),
		('p','reader','/admin/administrators','GET','admin:list'),
		('p','reader','/admin/roles','GET','role:list'),
		('p','editor','/admin/datarules/create','POST','datarule:create'),
		('p','custom','/admin/menus/update','POST','menu:update')`)
	current := snapshot()
	// 从终态克隆库回放旧目标，列表导航和借用新建权限的抽屉仍使用原有页面地址。
	for _, m := range []struct{ code, method, path string }{
		{"admin:list", "GET", page},
		{"admin:create", "POST", page + "/create"},
		{"admin:edit", "POST", page + "/update"},
		{"admin:delete", "POST", page + "/delete"},
		{"role:list", "GET", "/admin/roles"},
		{"role:create", "POST", "/admin/roles/create"},
		{"role:update", "POST", "/admin/roles/update"},
		{"role:delete", "POST", "/admin/roles/delete"},
		{"datarule:list", "GET", "/admin/datarules"},
		{"datarule:create", "POST", "/admin/datarules/create"},
		{"datarule:update", "POST", "/admin/datarules/update"},
		{"datarule:delete", "POST", "/admin/datarules/delete"},
		{"menu:create", "POST", "/admin/menus/create"},
		{"menu:update", "POST", "/admin/menus/update"},
		{"menu:delete", "POST", "/admin/menus/delete"},
	} {
		old := "/api/" + strings.Replace(m.code, ":", "/", 1)
		var count int64
		if err := db.Raw(`SELECT count(*) FROM sys_resource r JOIN sys_casbin_rule c
			ON r.permission_code=c.v3 AND r.api_path=c.v1 AND r.api_method=c.v2
			WHERE r.permission_code=? AND r.api_path=? AND r.api_method=? AND r.path=r.api_path
			  AND r.method=r.api_method AND c.ptype='p' AND c.v0='1'`, m.code, m.path, m.method).Scan(&count).Error; err != nil || count != 1 {
			t.Fatalf("出厂授权 %s 命中 %d 项，错误 %v", m.code, count, err)
		}
		exec(`UPDATE sys_resource SET api_path=?, path=CASE WHEN method='POST' AND path=? THEN ? ELSE path END
			WHERE api_path=? AND api_method=?`, old, m.path, old, m.path, m.method)
		exec(`UPDATE sys_casbin_rule SET v1=? WHERE ptype='p' AND v1=? AND v2=?`, old, m.path, m.method)
	}
	// 最后一项冲突时，已处理的列表、新建和编辑也必须回滚。
	exec(`INSERT INTO sys_casbin_rule (ptype,v0,v1,v2,v3) VALUES
		('p','other','/admin/menus/delete','POST','custom:delete')`)
	conflict := snapshot()
	if err := db.Exec(string(script)).Error; err == nil || !strings.Contains(err.Error(), "后台授权目标冲突") || snapshot() != conflict {
		t.Fatalf("目标冲突必须拒绝并回滚整批，错误 %v", err)
	}
	exec(`DELETE FROM sys_casbin_rule WHERE v0='other' AND v3='custom:delete'`)
	// 已经指向另一授权的菜单不能因为路径相同而无声改绑。
	exec(`INSERT INTO sys_resource (title, path, method, api_path, api_method) VALUES
		('自定义资源', '/admin/menus/update', 'POST', '/api/menu/delete', 'POST')`)
	conflict = snapshot()
	if err := db.Exec(string(script)).Error; err == nil || !strings.Contains(err.Error(), "绑定其他授权目标") || snapshot() != conflict {
		t.Fatalf("入口冲突必须拒绝并回滚整批，错误 %v", err)
	}
	exec(`DELETE FROM sys_resource WHERE path='/admin/menus/update' AND api_path='/api/menu/delete'`)
	for i := 1; i <= 2; i++ {
		exec(string(script))
		if snapshot() != current {
			t.Fatalf("第 %d 次迁移后资源或授权与预期不一致", i)
		}
	}

	adapter, err := casbin.NewAdapter(db)
	if err != nil {
		t.Fatal(err)
	}
	enforcer, err := casbin.NewMemoryEnforcerForTest()
	if err != nil {
		t.Fatal(err)
	}
	enforcer.SetAdapter(adapter)
	if err := enforcer.LoadPolicy(); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		user, path, method string
		allowed            bool
	}{
		{"reader", page, "GET", true},
		{"reader", page + "/update", "POST", false},
		{"operator", page + "/update", "POST", true},
		{"operator", page + "/update", "GET", false},
		{"operator", page + "/delete", "POST", false},
		{"operator", "/api/admin/edit", "POST", false},
		{"operator", "/api/admin/detail", "GET", false},
		{"reader", "/admin/roles", "GET", true},
		{"reader", "/admin/roles/create", "POST", false},
		{"operator", "/admin/datarules/create", "POST", true},
		{"operator", "/admin/roles/create", "POST", false},
		{"operator", "/admin/menus/update", "POST", false},
		{"custom", "/admin/menus/update", "POST", true},
		{"custom", "/admin/menus/delete", "POST", false},
	} {
		got, err := enforcer.Enforce(tc.user, tc.path, tc.method)
		if err != nil || got != tc.allowed {
			t.Errorf("%s %s %s 授权=%v，期望 %v，错误 %v", tc.user, tc.method, tc.path, got, tc.allowed, err)
		}
	}
}
