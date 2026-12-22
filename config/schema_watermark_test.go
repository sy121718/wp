package config

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"os"
	"strings"
	"testing"

	"gorm.io/driver/postgres"
	"gorm.io/gorm"

	"go_wp/public/schema"
)

func openLocalAdminPGForConfigTest(t *testing.T) (*gorm.DB, string, string, string, string) {
	t.Helper()
	raw, err := os.ReadFile("../config.yaml")
	if err != nil {
		t.Skipf("读取 ../config.yaml 失败，跳过隔离 PG 测试: %v", err)
	}
	cfg, err := LoadBytes(raw)
	if err != nil {
		t.Fatalf("解析 ../config.yaml 失败: %v", err)
	}
	host := cfg.Database.Host
	if v := strings.TrimSpace(os.Getenv("GOWP_DATABASE_HOST")); v != "" {
		host = v
	}
	port := fmt.Sprintf("%d", cfg.Database.Port)
	if v := strings.TrimSpace(os.Getenv("GOWP_DATABASE_PORT")); v != "" {
		port = v
	}
	user := cfg.Database.User
	if v := strings.TrimSpace(os.Getenv("GOWP_DATABASE_USER")); v != "" {
		user = v
	}
	pass := cfg.Database.Password
	if v, ok := os.LookupEnv("GOWP_DATABASE_PASSWORD"); ok {
		pass = v
	}
	dsn := buildTestPGDSN(host, port, user, pass, "postgres")
	admin, err := gorm.Open(postgres.Open(dsn), &gorm.Config{})
	if err != nil {
		t.Skipf("本地 PostgreSQL 不可用，跳过测试: %v", err)
	}
	sqlDB, err := admin.DB()
	if err != nil {
		t.Fatalf("获取 admin sql.DB 失败: %v", err)
	}
	t.Cleanup(func() { _ = sqlDB.Close() })
	return admin, host, port, user, pass
}

func buildTestPGDSN(host, port, user, pass, dbname string) string {
	parts := []string{
		"host=" + host,
		"port=" + port,
		"user=" + user,
		"dbname=" + dbname,
		"sslmode=disable",
	}
	if pass != "" {
		parts = append(parts, "password="+pass)
	}
	return strings.Join(parts, " ")
}

func newIsolatedWatermarkDB(t *testing.T) (*gorm.DB, string, string, string, string) {
	t.Helper()
	admin, host, port, user, pass := openLocalAdminPGForConfigTest(t)
	var b [4]byte
	if _, err := rand.Read(b[:]); err != nil {
		t.Fatalf("rand: %v", err)
	}
	dbName := "fw007_wm_" + hex.EncodeToString(b[:])
	if err := admin.Exec(fmt.Sprintf(`CREATE DATABASE "%s"`, dbName)).Error; err != nil {
		t.Fatalf("创建临时库 %s 失败: %v", dbName, err)
	}
	t.Cleanup(func() {
		_ = admin.Exec(fmt.Sprintf(`DROP DATABASE IF EXISTS "%s" WITH (FORCE)`, dbName)).Error
	})
	dsn := buildTestPGDSN(host, port, user, pass, dbName)
	db, err := gorm.Open(postgres.Open(dsn), &gorm.Config{})
	if err != nil {
		t.Fatalf("连接临时库失败: %v", err)
	}
	sqlDB, err := db.DB()
	if err != nil {
		t.Fatalf("获取临时库 sql.DB 失败: %v", err)
	}
	t.Cleanup(func() { _ = sqlDB.Close() })
	return db, host, port, user, dbName
}

func TestVerifySchemaWatermark(t *testing.T) {
	db, _, _, _, _ := newIsolatedWatermarkDB(t)

	// 1. 缺 sys_baseline 表 → 拒绝启动
	if err := verifySchemaWatermark(db); err == nil || !strings.Contains(err.Error(), "缺少 public.sys_baseline 表") {
		t.Fatalf("缺表应返回清晰错误，实际: %v", err)
	}

	// 2. 建表但为空 → 拒绝启动
	if err := db.Exec(`
		CREATE TABLE public.sys_baseline (
			id bigserial PRIMARY KEY,
			version text NOT NULL,
			manifest_sha256 char(64) NOT NULL,
			applied_at timestamptz NOT NULL DEFAULT now(),
			note text NOT NULL DEFAULT ''
		)`).Error; err != nil {
		t.Fatalf("建 sys_baseline 失败: %v", err)
	}
	if err := verifySchemaWatermark(db); err == nil || !strings.Contains(err.Error(), "public.sys_baseline 为空") {
		t.Fatalf("空表应返回清晰错误，实际: %v", err)
	}

	// 3. 旧水位/摘要不匹配 → 拒绝启动
	staleHash := strings.Repeat("0", 64)
	if err := db.Exec(`INSERT INTO public.sys_baseline (version, manifest_sha256, note) VALUES (?, ?, ?)`,
		"schema-00000000", staleHash, "stale").Error; err != nil {
		t.Fatalf("插入旧水位失败: %v", err)
	}
	if err := verifySchemaWatermark(db); err == nil || !strings.Contains(err.Error(), "数据库水位不匹配") {
		t.Fatalf("旧水位应返回不匹配错误，实际: %v", err)
	}

	// 4. 正确水位 → 通过
	if err := db.Exec(`UPDATE public.sys_baseline SET version = ?, manifest_sha256 = ?`,
		schema.Version(), schema.Digest()).Error; err != nil {
		t.Fatalf("更新正确水位失败: %v", err)
	}
	if err := verifySchemaWatermark(db); err != nil {
		t.Fatalf("正确水位应通过只读校验，实际: %v", err)
	}

	// 5. 无 SELECT 权限角色读取 → 拒绝启动
	var rb [4]byte
	_, _ = rand.Read(rb[:])
	role := "fw007_noread_" + hex.EncodeToString(rb[:])
	if err := db.Exec("CREATE ROLE " + role + " NOLOGIN").Error; err != nil {
		t.Fatalf("创建无权角色失败: %v", err)
	}
	t.Cleanup(func() {
		_ = db.Exec("RESET ROLE").Error
		_ = db.Exec("DROP ROLE IF EXISTS " + role).Error
	})
	if err := db.Exec("REVOKE ALL ON public.sys_baseline FROM PUBLIC").Error; err != nil {
		t.Fatalf("收回 PUBLIC 权限失败: %v", err)
	}
	if err := db.Exec("SET ROLE " + role).Error; err != nil {
		t.Fatalf("切换角色失败: %v", err)
	}
	if err := verifySchemaWatermark(db); err == nil || !strings.Contains(err.Error(), "无法读取 public.sys_baseline") {
		t.Fatalf("无读权限应拒绝启动，实际: %v", err)
	}
	if err := db.Exec("RESET ROLE").Error; err != nil {
		t.Fatalf("恢复角色失败: %v", err)
	}
}
