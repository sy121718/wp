package schema

import (
	"fmt"
	"github.com/google/uuid"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"os"
	"strings"
	"testing"
)

func TestBusinessEntityStructure(t *testing.T) {
	names := []string{"business_entities", "business_entity_members", "business_entity_projects", "business_entity_resource_grants", "business_entity_site_grants"}
	sql, err := TableStructureSQL(names)
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range names {
		for _, fragment := range []string{"CREATE TABLE public." + name, "ALTER TABLE public." + name + " FORCE ROW LEVEL SECURITY", "ON public." + name + " FOR SELECT USING (CASE WHEN current_user='businessentity_checker'"} {
			if !strings.Contains(sql, fragment) {
				t.Fatalf("缺少 %s", fragment)
			}
		}
	}
	if strings.Index(sql, "CREATE FUNCTION public.be_member") < strings.LastIndex(sql, "CREATE TABLE public.") {
		t.Fatal("函数早于依赖表")
	}
	if strings.Contains(sql, "CREATE ROLE") {
		t.Fatal("子集装载不应隐式准备全局角色")
	}
}

// 只在调用者显式提供隔离PG端点时运行；不触碰默认业务库。
func TestBusinessEntityInstallPrivileges(t *testing.T) {
	if os.Getenv("PGHOST") == "" || os.Getenv("PGPORT") == "" || os.Getenv("PGDATABASE") == "" {
		t.Skip("需要显式隔离PG端点")
	}
	dsn := func(user, db string) string {
		return fmt.Sprintf("host=%s port=%s user=%s dbname=%s sslmode=disable password='%s'", os.Getenv("PGHOST"), os.Getenv("PGPORT"), user, db, os.Getenv("PGPASSWORD"))
	}
	admin, err := gorm.Open(postgres.Open(dsn(os.Getenv("PGUSER"), os.Getenv("PGDATABASE"))), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	pool, err := admin.DB()
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	suffix := strings.ReplaceAll(uuid.NewString(), "-", "")
	role, dbName := "be_installer_"+suffix, "be_install_"+suffix
	exec := func(sql string) {
		t.Helper()
		if err := admin.Exec(sql).Error; err != nil {
			t.Fatal(err)
		}
	}
	password := strings.ReplaceAll(uuid.NewString(), "-", "")
	exec("CREATE ROLE " + role + " LOGIN NOSUPERUSER NOBYPASSRLS NOCREATEROLE PASSWORD '" + password + "'")
	defer exec("DROP ROLE " + role)
	exec("CREATE DATABASE " + dbName + " OWNER " + role)
	defer exec("DROP DATABASE " + dbName)
	low, err := gorm.Open(postgres.Open(dsn(role, dbName)+" password="+password), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	lowPool, err := low.DB()
	if err != nil {
		t.Fatal(err)
	}
	defer lowPool.Close()
	// 单独验证新增checker的CREATEROLE前置，避免被既有vector扩展前置遮蔽。
	base := mustRead("base.sql")
	start := strings.Index(base, "DO $be$")
	end := start + strings.Index(base[start:], "$be$;") + len("$be$;")
	prepare := strings.ReplaceAll(base[start:end], "businessentity_checker", "be_absent_"+suffix)
	if err := low.Exec(prepare).Error; err == nil || !strings.Contains(err.Error(), "42501") {
		t.Fatalf("无CREATEROLE应拒绝checker准备: %v", err)
	} else {
		t.Logf("checker准备明确拒绝: %v", err)
	}
	err = Apply(low)
	if err == nil || !strings.Contains(err.Error(), "42501") {
		t.Fatalf("无管理权限应明确失败，实际 %v", err)
	}
	t.Logf("非管理角色完整Apply明确拒绝: %v", err)
	var count int64
	if err := low.Raw("SELECT count(*) FROM pg_tables WHERE schemaname='public'").Scan(&count).Error; err != nil || count != 0 {
		t.Fatalf("失败未原子回滚 count=%d err=%v", count, err)
	}
}
