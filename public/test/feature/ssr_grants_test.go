package feature

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"go_wp/pkg/casbin"
	mw "go_wp/pkg/middleware"
	"go_wp/pkg/web"
	"go_wp/public/test/support"
)

type ssrGrantMove struct {
	old, current web.APITarget
}

// 迁移清单同时作为退役台账。校验每行都被识别，不能静默漏掉格式变化的目标。
func ssrGrantMoves(t *testing.T) (string, []ssrGrantMove) {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(support.RepoRoot(t), "scripts/move-ssr-grants.sql"))
	if err != nil {
		t.Fatal(err)
	}
	script := string(data)
	_, body, ok := strings.Cut(script, "FROM (VALUES")
	body, _, end := strings.Cut(body, ") AS routes")
	if !ok || !end {
		t.Fatal("缺少退役入口清单")
	}
	pattern := regexp.MustCompile(`^\('(GET|POST|DELETE)', '(/api/[^']+)', '(GET|POST)', '(/admin/[^']+)'\),?$`)
	var moves []ssrGrantMove
	seen := map[web.APITarget]bool{}
	for _, line := range strings.Split(strings.TrimSpace(body), "\n") {
		m := pattern.FindStringSubmatch(strings.TrimSpace(line))
		if m == nil {
			t.Fatalf("不能解析授权映射 %q", line)
		}
		move := ssrGrantMove{web.APITarget{Method: m[1], Path: m[2]}, web.APITarget{Method: m[3], Path: m[4]}}
		if seen[move.old] || seen[move.current] {
			t.Fatalf("重复授权映射 %v", move)
		}
		seen[move.old], seen[move.current] = true, true
		moves = append(moves, move)
	}
	return script, moves
}

func assertSSRGrantRoutes(t *testing.T, engine *web.Router, moves []ssrGrantMove) {
	t.Helper()
	retired, pending := map[web.APITarget]bool{}, map[web.APITarget]bool{}
	for _, m := range moves {
		retired[m.old], pending[m.current] = true, true
	}
	for _, r := range engine.Routes() {
		key := web.APITarget{Method: r.Method, Path: r.Path}
		if retired[key] {
			t.Errorf("退役 JSON 入口重新注册 %v", key)
		}
		raw, _ := engine.RouteMeta(r.Method, r.Path, mw.RouteAuthzMetaKey)
		guard, protected := raw.(mw.AuthzTarget)
		if guard.Obj == "" {
			guard.Obj = r.Path
		}
		if guard.Act == "" {
			guard.Act = r.Method
		}
		target := web.APITarget{Method: guard.Act, Path: guard.Obj}
		if pending[key] {
			if !protected || target != key || r.Protocol == web.ProtocolJSON {
				t.Errorf("新界面目标 %v 未独立授权，得到 %v %v", key, target, r.Protocol)
			}
			delete(pending, key)
		}
		if protected && retired[target] {
			t.Errorf("入口 %v 仍依赖退役目标 %v", key, target)
		}
		extra, _ := engine.RouteMeta(r.Method, r.Path, mw.AdditionalAuthzKey)
		if guards, ok := extra.(*[]mw.AuthzTarget); ok && guards != nil {
			for _, g := range *guards {
				if retired[web.APITarget{Method: g.Act, Path: g.Obj}] {
					t.Errorf("入口 %v 的附加守卫仍依赖退役目标 %v", key, g)
				}
			}
		}
	}
	if len(pending) != 0 {
		t.Errorf("迁移后的目标未注册 %v", pending)
	}
	for _, api := range engine.APIEntries() {
		for _, target := range api.Meta.ActingAs {
			if retired[target] {
				t.Errorf("代调 %s %s 仍依赖退役目标 %v", api.Method, api.Pattern, target)
			}
		}
	}
}

func TestMoveSSRGrants(t *testing.T) {
	script, moves := ssrGrantMoves(t)
	db := support.NewMigratedPGTestDB(t)
	exec := func(sql string, args ...any) {
		t.Helper()
		if err := db.Exec(sql, args...).Error; err != nil {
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
	for _, m := range moves {
		var valid bool
		if err := db.Raw(`SELECT EXISTS (
            SELECT FROM sys_resource r JOIN sys_casbin_rule c
            ON (r.permission_code,r.api_path,r.api_method)=(c.v3,c.v1,c.v2)
            WHERE (r.api_method,r.api_path)=(?,?) AND r.deleted_at IS NULL
              AND c.ptype='p' AND c.v0='1'
        ) AND NOT EXISTS (SELECT FROM sys_resource WHERE deleted_at IS NULL AND
             ((api_method,api_path)=(?,?) OR (method,path)=(?,?)))
          AND NOT EXISTS (SELECT FROM sys_casbin_rule WHERE ptype='p' AND (v2,v1)=(?,?))`,
			m.current.Method, m.current.Path, m.old.Method, m.old.Path, m.old.Method, m.old.Path, m.old.Method, m.old.Path).Scan(&valid).Error; err != nil || !valid {
			t.Fatalf("出厂授权缺失或残留 %v %v", m, err)
		}
	}
	exec(`INSERT INTO sys_resource(title,path,method,api_path,api_method,deleted_at) VALUES
        ('个人快捷入口','/admin/site-shortcut','GET','/admin/sites/delete','POST',NULL),
        ('已删除','/api/sites/{id}','DELETE','/api/sites/{id}','DELETE',now())`)
	exec(`INSERT INTO sys_casbin_rule(ptype,v0,v1,v2,v3) VALUES
        ('g','operator','site_editor',NULL,NULL), ('g2','site_editor','active',NULL,NULL),
        ('p','site_editor','/admin/sites/delete','POST','project:site_delete'),
        ('p','reader','/api/sites/{id}','GET','project:site_get'),
        ('p','custom','/admin/sites/domains/unbind','POST','project:site_domain_unbind')`)
	expected := snapshot()
	// 回放历史授权。保留别名和已有导航，模拟旧 API 入口地址与对应方法。
	for _, m := range moves {
		exec(`UPDATE sys_resource SET api_method=?,api_path=?,
            method=CASE WHEN (method,path)=(api_method,api_path) AND is_hidden=1 THEN ? ELSE method END,
            path=CASE WHEN (method,path)=(api_method,api_path) AND is_hidden=1 THEN ? ELSE path END
            WHERE deleted_at IS NULL AND (api_method,api_path)=(?,?)`,
			m.old.Method, m.old.Path, m.old.Method, m.old.Path, m.current.Method, m.current.Path)
		exec(`UPDATE sys_casbin_rule SET v2=?,v1=? WHERE ptype='p' AND (v2,v1)=(?,?)`,
			m.old.Method, m.old.Path, m.current.Method, m.current.Path)
	}
	conflict := func(reason string) {
		t.Helper()
		before := snapshot()
		if err := db.Exec(script).Error; err == nil || !strings.Contains(err.Error(), reason) || snapshot() != before {
			t.Fatalf("%s 应拒绝并回滚整批，得到 %v", reason, err)
		}
	}
	last := moves[len(moves)-1].current
	exec(`INSERT INTO sys_casbin_rule(ptype,v0,v1,v2,v3) VALUES('p','custom',?,?,'other:grant')`, last.Path, last.Method)
	conflict("后台授权目标冲突")
	exec(`DELETE FROM sys_casbin_rule WHERE v3='other:grant'`)
	exec(`INSERT INTO sys_resource(title,path,method,api_path,api_method) VALUES ('冲突入口',?,?,'/admin/other','GET')`, last.Path, last.Method)
	conflict("绑定其他授权目标")
	exec(`DELETE FROM sys_resource WHERE title='冲突入口'`)
	for i := 1; i <= 2; i++ {
		exec(script)
		if snapshot() != expected {
			t.Fatalf("第 %d 次迁移后授权与预期不一致", i)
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
		user, method, path string
		allow              bool
	}{
		{"operator", "POST", "/admin/sites/delete", true},
		{"operator", "DELETE", "/admin/sites/delete", false},
		{"operator", "DELETE", "/api/sites/{id}", false},
		{"operator", "GET", "/api/sites/{id}", false},
		{"reader", "GET", "/api/sites/{id}", true},
		{"reader", "POST", "/admin/sites/delete", false},
		{"custom", "POST", "/admin/sites/domains/unbind", true},
		{"custom", "POST", "/admin/sites/delete", false},
	} {
		got, err := enforcer.Enforce(tc.user, tc.path, tc.method)
		if err != nil || got != tc.allow {
			t.Errorf("授权 %v 得到 %v %v", tc, got, err)
		}
	}
}
