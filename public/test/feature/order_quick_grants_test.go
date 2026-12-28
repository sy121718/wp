package feature

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"go_wp/public/test/support"
)

func TestRetireOrderQuickAction(t *testing.T) {
	data, err := os.ReadFile(filepath.Join(support.RepoRoot(t), "scripts/retire-order-quick-action.sql"))
	if err != nil {
		t.Fatal(err)
	}
	db := support.NewMigratedPGTestDB(t)
	exec := func(sql string) {
		t.Helper()
		if err := db.Exec(sql).Error; err != nil {
			t.Fatal(err)
		}
	}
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
	var clean bool
	if err := db.Raw(`SELECT NOT EXISTS (SELECT FROM sys_resource WHERE permission_code='order:quick_action')
        AND NOT EXISTS (SELECT FROM sys_casbin_rule WHERE v3='order:quick_action')`).Scan(&clean).Error; err != nil || !clean {
		t.Fatalf("出厂仍含旧权限 %v", err)
	}
	exec(`INSERT INTO sys_resource(title,permission_code,path,method,api_path,api_method,is_system) VALUES
    ('自定义提交','custom:post','/admin/orders/quick-action','POST','/admin/orders/quick-action','POST',0),
    ('快捷操作','order:quick_action','/admin/orders/quick-action','GET','/admin/orders/quick-action','GET',1)`)
	exec(`INSERT INTO sys_casbin_rule(ptype,v0,v1,v2,v3) VALUES
    ('p','operator','/api/order/status','POST','order:status'),
    ('p','custom','/admin/orders/quick-action','POST','custom:post'),
    ('g','viewer','10',NULL,NULL)`)
	expected := snapshot()
	exec(`INSERT INTO sys_casbin_rule(ptype,v0,v1,v2,v3) VALUES
    ('p','1','/admin/orders/quick-action','GET','order:quick_action'),
    ('p','viewer','/admin/orders/quick-action','GET','order:quick_action')`)
	conflict := func(reason string) {
		t.Helper()
		before := snapshot()
		if err := db.Exec(string(data)).Error; err == nil || !strings.Contains(err.Error(), reason) || snapshot() != before {
			t.Fatalf("应回滚 %s，得到 %v", reason, err)
		}
	}
	exec(`INSERT INTO sys_casbin_rule(ptype,v0,v1,v2,v3) VALUES('p','custom','/admin/orders/quick-action','GET','custom:get')`)
	conflict("策略冲突")
	exec(`DELETE FROM sys_casbin_rule WHERE v3='custom:get'`)
	exec(`UPDATE sys_resource SET api_path='/admin/other' WHERE permission_code='order:quick_action'`)
	conflict("资源冲突")
	exec(`UPDATE sys_resource SET api_path='/admin/orders/quick-action' WHERE permission_code='order:quick_action'`)
	exec(string(data))
	after := snapshot()
	exec(string(data))
	if snapshot() != after {
		t.Fatal("重复执行修改了数据")
	}
	// 仅复原软删除时间后，全表应与加入历史策略前完全一致。
	res := db.Exec(`UPDATE sys_resource SET deleted_at=NULL WHERE permission_code='order:quick_action' AND deleted_at IS NOT NULL`)
	if res.Error != nil || res.RowsAffected != 1 || snapshot() != expected {
		t.Fatalf("标签未退役或其他授权发生变化 %v", res.Error)
	}
}
