package main

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"os"
	"strings"
	"testing"

	"golang.org/x/crypto/bcrypt"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"

	"go_wp/config"
	"go_wp/public/schema"
)

func TestValidateInitAdminInput(t *testing.T) {
	badCases := []struct {
		name     string
		username string
		password string
	}{
		{"空用户名", "", "StrongPass!234"},
		{"过短用户名", "ab", "StrongPass!234"},
		{"非法字符用户名", "bad user", "StrongPass!234"},
		{"过短密码", "opsadmin", "Short1!"},
		{"与用户名相同", "opsadmin12345", "opsadmin12345"},
		{"常见弱口令", "opsadmin", "password123456"},
		{"重复片段伪随机", "opsadmin", "Ab12Ab12Ab12"},
		{"纯字母无数字或符号", "opsadmin", "OnlyLettersHere"},
	}
	for _, tc := range badCases {
		t.Run(tc.name, func(t *testing.T) {
			if err := validateInitAdminInput(tc.username, tc.password); err == nil {
				t.Fatalf("应拒绝 %s（username=%q）", tc.name, tc.username)
			}
		})
	}
	if err := validateInitAdminInput("opsadmin", "V3ryStrong#Pass99"); err != nil {
		t.Fatalf("合法账号密码应通过校验: %v", err)
	}
}

func buildCmdTestDSN(host, port, user, pass, dbname string) string {
	parts := []string{"host=" + host, "port=" + port, "user=" + user, "dbname=" + dbname, "sslmode=disable"}
	if pass != "" {
		parts = append(parts, "password="+pass)
	}
	return strings.Join(parts, " ")
}

func openIsolatedSchemaDBForCmdTest(t *testing.T) *gorm.DB {
	t.Helper()
	raw, err := os.ReadFile("../config.yaml")
	if err != nil {
		t.Skipf("读取 ../config.yaml 失败，跳过隔离 PG 测试: %v", err)
	}
	cfg, err := config.LoadBytes(raw)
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
	adminDSN := buildCmdTestDSN(host, port, user, pass, "postgres")
	admin, err := gorm.Open(postgres.Open(adminDSN), &gorm.Config{})
	if err != nil {
		t.Skipf("本地 PostgreSQL 不可用，跳过测试: %v", err)
	}
	adminSQL, _ := admin.DB()
	t.Cleanup(func() { _ = adminSQL.Close() })

	var b [4]byte
	_, _ = rand.Read(b[:])
	dbName := "fw010_initadmin_" + hex.EncodeToString(b[:])
	if err := admin.Exec(fmt.Sprintf(`CREATE DATABASE "%s"`, dbName)).Error; err != nil {
		t.Fatalf("建临时库失败: %v", err)
	}
	t.Cleanup(func() {
		_ = admin.Exec(fmt.Sprintf(`DROP DATABASE IF EXISTS "%s" WITH (FORCE)`, dbName)).Error
	})
	dsn := buildCmdTestDSN(host, port, user, pass, dbName)
	db, err := gorm.Open(postgres.Open(dsn), &gorm.Config{})
	if err != nil {
		t.Fatalf("连接临时库失败: %v", err)
	}
	dbSQL, _ := db.DB()
	t.Cleanup(func() { _ = dbSQL.Close() })

	if err := db.Exec("CREATE SCHEMA IF NOT EXISTS ext_shared").Error; err != nil {
		t.Fatalf("创建 ext_shared 失败: %v", err)
	}
	if err := schema.Apply(db); err != nil {
		t.Fatalf("载入 schema 失败: %v", err)
	}
	return db
}

func TestInitAdminAccount_IdempotentAndNoOverwrite(t *testing.T) {
	db := openIsolatedSchemaDBForCmdTest(t)
	ctx := context.Background()

	// 清空默认种子 admin 以验证真正空库场景下的首管理员初始化。
	if err := db.Exec("DELETE FROM public.sys_admin WHERE username = 'admin'").Error; err != nil {
		t.Fatalf("清理默认种子行失败: %v", err)
	}

	firstPass := "FirstStrong#Pass2026"
	secondPass := "SecondStrong#Pass9999"

	res1, err := initAdminAccount(ctx, db, "opsadmin", "运维管理员", firstPass)
	if err != nil {
		t.Fatalf("首次初始化管理员失败: %v", err)
	}
	if !res1.Created || res1.ID <= 0 {
		t.Fatalf("期望首次创建成功，实际: %+v", res1)
	}

	var stored struct {
		ID       int64
		Password string
		Status   int
		IsAdmin  int
	}
	if err := db.Raw("SELECT id, password, status, is_admin FROM public.sys_admin WHERE username = 'opsadmin'").Scan(&stored).Error; err != nil {
		t.Fatalf("读取新管理员失败: %v", err)
	}
	if stored.IsAdmin != 1 || stored.Status != 1 {
		t.Fatalf("新管理员应为启用态超级管理员: %+v", stored)
	}
	if err := bcrypt.CompareHashAndPassword([]byte(stored.Password), []byte(firstPass)); err != nil {
		t.Fatalf("首个密码哈希校验失败: %v", err)
	}
	if res1.ID != 1 && res1.PoliciesAdded == 0 {
		t.Fatalf("id != 1 的新超管应复制 v0='1' 的 Casbin 策略，实际 copied=0")
	}

	// 重复执行必须幂等，不得覆盖已有密码。
	res2, err := initAdminAccount(ctx, db, "opsadmin", "被修改名称", secondPass)
	if err != nil {
		t.Fatalf("重复初始化应幂等返回 nil，实际: %v", err)
	}
	if res2.Created {
		t.Fatalf("重复初始化不应标记 Created=true: %+v", res2)
	}

	var storedAfter struct {
		Password string
		Name     string
	}
	if err := db.Raw("SELECT password, name FROM public.sys_admin WHERE username = 'opsadmin'").Scan(&storedAfter).Error; err != nil {
		t.Fatalf("复读管理员失败: %v", err)
	}
	if err := bcrypt.CompareHashAndPassword([]byte(storedAfter.Password), []byte(firstPass)); err != nil {
		t.Fatalf("重复执行后原密码必须仍然有效: %v", err)
	}
	if err := bcrypt.CompareHashAndPassword([]byte(storedAfter.Password), []byte(secondPass)); err == nil {
		t.Fatalf("重复执行绝不能覆盖已有管理员密码")
	}
	if storedAfter.Name != "运维管理员" {
		t.Fatalf("重复执行绝不能覆盖显示名，实际 %q", storedAfter.Name)
	}
}
