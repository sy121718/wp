package rlstest

import (
	"context"
	"fmt"
	"gorm.io/driver/postgres"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"go_wp/public/test/support"
	"gorm.io/gorm"
)

func TestBusinessEntityScope(t *testing.T) {
	db := support.NewMigratedPGTestDB(t)
	// 模板由完整 schema.Apply 构建，每次测试再克隆隔离库。
	must := func(sql string, args ...any) {
		t.Helper()
		if err := db.Session(&gorm.Session{NewDB: true}).Exec(sql, args...).Error; err != nil {
			t.Fatalf("%s: %v", sql, err)
		}
	}
	check := func(sql string, want bool, args ...any) {
		t.Helper()
		var got bool
		if err := db.Session(&gorm.Session{NewDB: true}).Raw(sql, args...).Scan(&got).Error; err != nil || got != want {
			t.Fatalf("%s got=%v want=%v err=%v", sql, got, want, err)
		}
	}
	subject, other, project, site := uuid.NewString(), uuid.NewString(), uuid.NewString(), uuid.NewString()
	const audit = "1,1,'test',now(),now()"
	must("INSERT INTO sys_admin(id,username,password,status,is_admin) VALUES (91001,'be_root','x',1,1),(91002,'be_member','x',1,0),(91003,'be_inactive','x',0,1)")
	must("INSERT INTO business_entities(id,code,name,create_by,update_by,reason,create_time,update_time) VALUES (?,'be_a','A',"+audit+"),(?,'be_b','B',"+audit+")", subject, other)
	must("INSERT INTO business_entity_members(subject_id,admin_id,status,create_by,update_by,reason,create_time,update_time) VALUES (?,91001,'active',"+audit+"),(?,91002,'active',"+audit+"),(?,91003,'active',"+audit+")", subject, subject, subject)
	must("INSERT INTO projects(id,name,settings,create_time,update_time) VALUES (?,'BE','{}',now(),now())", project)
	must("INSERT INTO sites(id,project_id,code,name) VALUES (?,?,'be_site','Site')", site, project)
	must("INSERT INTO business_entity_projects(project_id,subject_id,create_by,update_by,reason,create_time,update_time) VALUES (?,?,"+audit+")", project, subject)
	must("INSERT INTO business_entity_resource_grants(subject_id,admin_id,resource_kind,resource_key,capability,status,create_by,update_by,reason,create_time,update_time) VALUES (?,91002,'product','p1','edit','active',"+audit+"),(?,91002,'warehouse','w1','stock','active',"+audit+")", subject, subject)
	must("INSERT INTO business_entity_site_grants(subject_id,admin_id,project_id,site_id,capability,status,create_by,update_by,reason,create_time,update_time) VALUES (?,91002,?,?,'launch','active',"+audit+")", subject, project, site)
	sigs := "public.be_subject(), public.be_actor(), public.be_is_active_admin(bigint,boolean), public.be_member(uuid,bigint), public.be_govern(uuid,bigint), public.be_resource(uuid,bigint,text,text,text), public.be_site(uuid,bigint,uuid,uuid,text), public.be_lock_scope(uuid,bigint)"
	for range 2 {
		role := "be_runtime_" + strings.ReplaceAll(uuid.NewString(), "-", "")
		password := strings.ReplaceAll(uuid.NewString(), "-", "")
		must("CREATE ROLE " + role + " LOGIN NOSUPERUSER NOBYPASSRLS NOINHERIT PASSWORD '" + password + "'")
		must("GRANT USAGE ON SCHEMA public TO " + role)
		must("GRANT SELECT,INSERT,UPDATE,DELETE ON business_entities,business_entity_members,business_entity_projects,business_entity_resource_grants,business_entity_site_grants TO " + role)
		must("GRANT EXECUTE ON FUNCTION " + sigs + " TO " + role)
		var database string
		if err := db.Session(&gorm.Session{NewDB: true}).Raw("SELECT current_database()").Scan(&database).Error; err != nil {
			t.Fatal(err)
		}
		runtime, err := gorm.Open(postgres.Open(fmt.Sprintf("host=%s port=%s user=%s password=%s dbname=%s sslmode=disable", os.Getenv("PGHOST"), os.Getenv("PGPORT"), role, password, database)), &gorm.Config{})
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() {
			p, e := runtime.DB()
			if e == nil {
				p.Close()
			}
		})
		err = runtime.Connection(func(conn *gorm.DB) error {
			original := db
			db = conn
			defer func() { db = original }()
			check("SELECT NOT rolsuper AND NOT rolbypassrls FROM pg_roles WHERE rolname=?", true, role)
			check("SELECT pg_has_role(?, 'businessentity_checker','MEMBER')", false, role)
			t.Logf("runtime=%s NOSUPER/NOBYPASS; checker membership=false", role)
			if err := db.Session(&gorm.Session{NewDB: true}).Exec("SET ROLE businessentity_checker").Error; err == nil {
				t.Fatal("runtime能SET ROLE checker")
			}
			must("SELECT set_config('app.subject_id','',false),set_config('app.actor_id','91001',false),set_config('app.subject_governance','91001',false)")
			check("SELECT count(*)>=2 FROM business_entities", true)
			check("SELECT count(*)=0 FROM business_entity_members", true)
			check("SELECT count(*)=0 FROM business_entity_resource_grants", true)
			check("SELECT count(*)=0 FROM business_entity_site_grants", true)
			rdir := db.Session(&gorm.Session{NewDB: true}).Exec("UPDATE business_entities SET name='directory-must-not-write'")
			if rdir.Error != nil || rdir.RowsAffected != 0 {
				t.Fatal("目录模式允许写入")
			}
			must("SELECT set_config('app.actor_id','91002',false),set_config('app.subject_governance','91002',false)")
			check("SELECT count(*)=0 FROM business_entities", true)
			must("SELECT set_config('app.subject_governance','',false)")
			for _, scope := range []string{"", "not-a-uuid", subject} {
				must("SELECT set_config('app.subject_id',?,false),set_config('app.actor_id','0',false)", scope)
				check("SELECT public.be_member(?::uuid,91002)", false, subject)
				check("SELECT public.be_lock_scope(?::uuid,91002)", false, subject)
				check("SELECT count(*)=0 FROM business_entities", true)
			}
			must("SELECT set_config('app.subject_id',?,false),set_config('app.actor_id','91002',false)", subject)
			check("SELECT count(*)=1 FROM business_entities", true)
			check("SELECT count(*)=1 FROM business_entity_members", true)
			check("SELECT public.be_member(?::uuid,91002)", true, subject)
			check("SELECT public.be_member(?::uuid,91002)", false, other)
			check("SELECT public.be_member(?::uuid,91001)", false, subject)
			for _, cap := range []string{"view", "edit", "launch", "stock"} {
				check("SELECT public.be_resource(?::uuid,91002,'product','p1',?)", cap == "edit", subject, cap)
				check("SELECT public.be_resource(?::uuid,91002,'warehouse','w1',?)", cap == "stock", subject, cap)
				check("SELECT public.be_site(?::uuid,91002,?::uuid,?::uuid,?)", cap == "launch", subject, project, site, cap)
			}
			must("SELECT set_config('app.actor_id','bad',false)")
			check("SELECT public.be_actor() IS NULL", true)
			must("SELECT set_config('app.actor_id','999999999999999999999999999999999999',false)")
			check("SELECT public.be_actor() IS NULL", true)
			must("SELECT set_config('app.actor_id','91003',false)")
			check("SELECT public.be_member(?::uuid,91003)", false, subject)
			must("SELECT set_config('app.actor_id','91002',false),set_config('app.subject_governance','91002',false)")
			check("SELECT public.be_govern(?::uuid,91002)", false, subject)
			r := db.Session(&gorm.Session{NewDB: true}).Exec("UPDATE business_entities SET name='forbidden' WHERE id=?", subject)
			if r.Error != nil || r.RowsAffected != 0 {
				t.Fatalf("普通UPDATE应0行: %v/%d", r.Error, r.RowsAffected)
			}
			r = db.Session(&gorm.Session{NewDB: true}).Exec("DELETE FROM business_entities WHERE id=?", subject)
			if r.Error != nil || r.RowsAffected != 0 {
				t.Fatal("普通DELETE未拒绝")
			}
			if err := db.Session(&gorm.Session{NewDB: true}).Exec("INSERT INTO business_entities(id,code,name,create_by,update_by,reason,create_time,update_time) VALUES (?,'bad','bad',"+audit+")", uuid.NewString()).Error; err == nil {
				t.Fatal("普通INSERT未拒绝")
			}
			must("SELECT set_config('app.actor_id','91001',false),set_config('app.subject_governance','091001',false)")
			check("SELECT public.be_govern(?::uuid,91001)", false, subject)
			must("SELECT set_config('app.subject_governance','91001',false)")
			check("SELECT public.be_govern(?::uuid,91001)", true, subject)
			fresh := uuid.NewString()
			must("SELECT set_config('app.subject_id',?,false)", fresh)
			check("SELECT public.be_lock_scope(?::uuid,91001)", true, fresh)
			must("INSERT INTO business_entities(id,code,name,create_by,update_by,reason,create_time,update_time) VALUES (?,?,'new',"+audit+")", fresh, "new_"+role)
			must("INSERT INTO business_entity_members(subject_id,admin_id,status,create_by,update_by,reason,create_time,update_time) VALUES (?,91001,'active',"+audit+")", fresh)
			check("SELECT public.be_member(?::uuid,91001)", true, fresh)
			must("SELECT set_config('app.subject_id',?,false)", subject)
			must("UPDATE business_entities SET name='governed' WHERE id=?", subject)
			if err := db.Session(&gorm.Session{NewDB: true}).Exec("UPDATE business_entities SET code='changed' WHERE id=?", subject).Error; err == nil {
				t.Fatal("允许换身份")
			}
			if err := db.Session(&gorm.Session{NewDB: true}).Exec("UPDATE business_entity_projects SET subject_id=? WHERE project_id=?", other, project).Error; err == nil {
				t.Fatal("允许换绑定")
			}
			r = db.Session(&gorm.Session{NewDB: true}).Exec("DELETE FROM business_entities WHERE id=?", subject)
			if r.Error != nil || r.RowsAffected != 0 {
				t.Fatal("治理DELETE未拒绝")
			}
			// 跨主体站点绑定即使治理通过也必须由复合FK拒绝。
			must("SELECT set_config('app.subject_id',?,false)", other)
			must("INSERT INTO business_entity_members(subject_id,admin_id,status,create_by,update_by,reason,create_time,update_time) VALUES (?,91001,'active',"+audit+") ON CONFLICT DO NOTHING", other)
			if err := db.Session(&gorm.Session{NewDB: true}).Exec("INSERT INTO business_entity_site_grants(subject_id,admin_id,project_id,site_id,capability,status,create_by,update_by,reason,create_time,update_time) VALUES (?,91001,?,?,'launch','active',"+audit+")", other, project, site).Error; err == nil || !strings.Contains(err.Error(), "23503") {
				t.Fatalf("跨主体FK未拦截: %v", err)
			}
			must("SELECT set_config('app.subject_id',?,false)", subject)
			for _, q := range []string{
				"UPDATE business_entities SET id=gen_random_uuid() WHERE id=?",
				"UPDATE business_entity_members SET admin_id=91003 WHERE subject_id=? AND admin_id=91002",
				"UPDATE business_entity_resource_grants SET resource_key='changed' WHERE subject_id=?",
				"UPDATE business_entity_site_grants SET capability='edit' WHERE subject_id=?",
			} {
				if err := db.Session(&gorm.Session{NewDB: true}).Exec(q, subject).Error; err == nil {
					t.Fatalf("身份可变: %s", q)
				}
			}
			must("UPDATE business_entity_resource_grants SET status='revoked' WHERE subject_id=? AND resource_key='p1'", subject)
			must("UPDATE business_entity_site_grants SET status='revoked' WHERE subject_id=?", subject)
			must("SELECT set_config('app.actor_id','91002',false)")
			check("SELECT public.be_resource(?::uuid,91002,'product','p1','edit')", false, subject)
			check("SELECT public.be_site(?::uuid,91002,?::uuid,?::uuid,'launch')", false, subject, project, site)
			must("SELECT set_config('app.actor_id','91001',false)")
			must("UPDATE business_entity_resource_grants SET status='active' WHERE subject_id=?", subject)
			must("UPDATE business_entity_site_grants SET status='active' WHERE subject_id=?", subject)
			must("UPDATE business_entity_members SET status='revoked' WHERE subject_id=? AND admin_id=91002", subject)
			must("SELECT set_config('app.actor_id','91002',false)")
			check("SELECT public.be_resource(?::uuid,91002,'product','p1','edit')", false, subject)
			must("SELECT set_config('app.actor_id','91001',false)")
			must("UPDATE business_entity_members SET status='active' WHERE subject_id=? AND admin_id=91002", subject)
			must("UPDATE business_entities SET status='disabled' WHERE id=?", subject)
			must("SELECT set_config('app.actor_id','91002',false)")
			check("SELECT public.be_member(?::uuid,91002)", false, subject)
			must("SELECT set_config('app.actor_id','91001',false)")
			check("SELECT public.be_govern(?::uuid,91001)", true, subject)
			must("UPDATE business_entities SET status='active' WHERE id=?", subject)
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
		businessEntityLockRace(t, db, runtime, subject)
		pool, e := runtime.DB()
		if e != nil {
			t.Fatal(e)
		}
		if e = pool.Close(); e != nil {
			t.Fatal(e)
		}
		must("DROP OWNED BY " + role)
		must("DROP ROLE " + role)
	}
	check("SELECT NOT rolcanlogin AND NOT rolsuper AND NOT rolbypassrls AND NOT rolinherit FROM pg_roles WHERE rolname='businessentity_checker'", true)
	check("SELECT NOT EXISTS(SELECT FROM pg_auth_members WHERE roleid='businessentity_checker'::regrole OR member='businessentity_checker'::regrole)", true)
	check("SELECT count(*)=7 AND bool_and(proowner='businessentity_checker'::regrole) AND bool_and(proconfig @> ARRAY['search_path=pg_catalog, public']) FROM pg_proc WHERE pronamespace='public'::regnamespace AND proname IN ('be_actor','be_subject','be_is_active_admin','be_member','be_govern','be_resource','be_site')", true)
	for _, table := range []string{"business_entities", "business_entity_members", "business_entity_projects", "business_entity_resource_grants", "business_entity_site_grants"} {
		check("SELECT relrowsecurity AND relforcerowsecurity FROM pg_class WHERE oid=?::regclass", true, table)
		for _, priv := range []string{"INSERT", "UPDATE", "DELETE", "TRUNCATE", "REFERENCES", "TRIGGER"} {
			check("SELECT has_table_privilege('businessentity_checker',?,?)", false, table, priv)
		}
	}
	check("SELECT proowner='businessentity_checker'::regrole AND prosecdef AND provolatile='v' AND proconfig @> ARRAY['search_path=pg_catalog, public'] FROM pg_proc WHERE oid='public.be_lock_scope(uuid,bigint)'::regprocedure", true)
	check("SELECT has_schema_privilege('businessentity_checker','public','CREATE')", false)
	check("SELECT has_column_privilege('businessentity_checker','sys_admin','password','SELECT')", false)
	t.Log(fmt.Sprintf("checker: NOLOGIN NOSUPER NOBYPASS NOINHERIT; seven stable function owners and volatile lock owner verified; five FORCE policies verified; no DML or public CREATE"))
}

func businessEntityLockRace(t *testing.T, admin, runtime *gorm.DB, subject string) {
	t.Helper()
	begin := func(actor string) *gorm.DB {
		tx := runtime.Begin()
		if tx.Error != nil {
			t.Fatal(tx.Error)
		}
		t.Cleanup(func() { tx.Rollback() })
		if err := tx.Exec("SELECT set_config('app.subject_id',?,true),set_config('app.actor_id',?,true),set_config('app.subject_governance',?,true)", subject, actor, actor).Error; err != nil {
			t.Fatal(err)
		}
		return tx
	}
	lock := func(tx *gorm.DB) (bool, error) {
		var ok bool
		err := tx.WithContext(context.Background()).Raw("SELECT public.be_lock_scope(?::uuid,public.be_actor())", subject).Scan(&ok).Error
		return ok, err
	}
	commit := func(tx *gorm.DB) {
		if err := tx.Commit().Error; err != nil {
			t.Fatal(err)
		}
	}
	waitBlocked := func(pid int) {
		deadline := time.After(3 * time.Second)
		tick := time.NewTicker(5 * time.Millisecond)
		defer tick.Stop()
		for {
			var blocked bool
			if err := admin.Raw("SELECT cardinality(pg_blocking_pids(?))>0", pid).Scan(&blocked).Error; err != nil {
				t.Fatal(err)
			}
			if blocked {
				return
			}
			select {
			case <-deadline:
				t.Fatal("未观察到真实advisory锁等待")
			case <-tick.C:
			}
		}
	}
	pid := func(tx *gorm.DB) int {
		var p int
		if err := tx.Raw("SELECT pg_backend_pid()").Scan(&p).Error; err != nil {
			t.Fatal(err)
		}
		return p
	}
	type result struct {
		ok  bool
		err error
	}
	member := begin("91002")
	if ok, err := lock(member); err != nil || !ok {
		t.Fatalf("成员持锁: %v %v", ok, err)
	}
	governance := begin("91001")
	governPID := pid(governance)
	done := make(chan result, 1)
	go func() {
		ok, err := lock(governance)
		if err == nil && ok {
			err = governance.Exec("UPDATE business_entity_members SET status='revoked' WHERE subject_id=? AND admin_id=91002", subject).Error
		}
		done <- result{ok, err}
	}()
	waitBlocked(governPID)
	commit(member)
	r := <-done
	if r.err != nil || !r.ok {
		t.Fatalf("撤权取得锁: %+v", r)
	}
	commit(governance)
	// 恢复成员后，反向验证等待中的成员不会沿用锁前权限快照。
	restore := begin("91001")
	if ok, err := lock(restore); err != nil || !ok {
		t.Fatal("恢复锁失败")
	}
	if err := restore.Exec("UPDATE business_entity_members SET status='active' WHERE subject_id=? AND admin_id=91002", subject).Error; err != nil {
		t.Fatal(err)
	}
	commit(restore)
	governance = begin("91001")
	if ok, err := lock(governance); err != nil || !ok {
		t.Fatal("治理锁失败")
	}
	member = begin("91002")
	memberPID := pid(member)
	go func() { ok, err := lock(member); done <- result{ok, err} }()
	waitBlocked(memberPID)
	if err := governance.Exec("UPDATE business_entity_members SET status='revoked' WHERE subject_id=? AND admin_id=91002", subject).Error; err != nil {
		t.Fatal(err)
	}
	commit(governance)
	r = <-done
	if r.err != nil || r.ok {
		t.Fatalf("撤权后成员锁应false: %+v", r)
	}
	commit(member)
	restore = begin("91001")
	if ok, err := lock(restore); err != nil || !ok {
		t.Fatal("恢复锁失败")
	}
	if err := restore.Exec("UPDATE business_entity_members SET status='active' WHERE subject_id=? AND admin_id=91002", subject).Error; err != nil {
		t.Fatal(err)
	}
	commit(restore)
	t.Log("真实并发：成员持锁→撤权等待；治理先撤权提交→等待成员锁后false")
}
