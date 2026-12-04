package queueprovider

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"os"
	"strings"
	"sync"
	"testing"

	"go_wp/public/schema"

	"gorm.io/driver/postgres"
	"gorm.io/gorm"
)

// pkg 层测试不能 import public/test/support：support 经 go_wp/config 反向 import pkg/queue，
// 会形成 import 环。这里直接建一次性库并载入 public/schema，只依赖 pkg 与 public 的非测试包。

var (
	pgOnce  sync.Once
	pgDB    *gorm.DB
	pgErr   error
	pgAdmin *gorm.DB
	pgName  string
)

func pgEnv(key, fallback string) string {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		return v
	}
	return fallback
}

func pgDSN(dbname string) string {
	return fmt.Sprintf(
		"host=%s port=%s user=%s password=%s dbname=%s sslmode=disable search_path=public,ext_shared",
		pgEnv("PGHOST", "127.0.0.1"),
		pgEnv("PGPORT", "5432"),
		pgEnv("PGUSER", "root"),
		pgEnv("PGPASSWORD", "root"),
		dbname,
	)
}

func randomDBHex() string {
	var buf [8]byte
	if _, err := rand.Read(buf[:]); err != nil {
		return "fallback"
	}
	return hex.EncodeToString(buf[:])
}

func setupPGOnce() {
	admin, err := gorm.Open(postgres.Open(pgDSN(pgEnv("PGDATABASE", "wp_test"))), &gorm.Config{})
	if err != nil {
		pgErr = err
		return
	}
	var one int
	if err := admin.Raw("SELECT 1").Scan(&one).Error; err != nil {
		pgErr = err
		return
	}

	name := "t_q_" + randomDBHex()
	if err := admin.Exec("CREATE DATABASE " + name).Error; err != nil {
		pgErr = fmt.Errorf("创建队列测试库失败: %w", err)
		return
	}
	db, err := gorm.Open(postgres.Open(pgDSN(name)), &gorm.Config{})
	if err != nil {
		_ = admin.Exec("DROP DATABASE IF EXISTS " + name).Error
		pgErr = err
		return
	}
	if err := schema.Apply(db); err != nil {
		_ = admin.Exec("DROP DATABASE IF EXISTS " + name + " WITH (FORCE)").Error
		pgErr = fmt.Errorf("队列测试库载入 schema 失败: %w", err)
		return
	}
	pgAdmin, pgDB, pgName = admin, db, name
}

// queueTestDB 返回共享测试库，并在每个用例前清空队列表，避免用例间串扰。
func queueTestDB(t *testing.T) *gorm.DB {
	t.Helper()
	pgOnce.Do(setupPGOnce)
	if pgErr != nil {
		if os.Getenv("WP_REQUIRE_PG") == "1" || os.Getenv("CI") != "" {
			t.Fatalf("本地 PostgreSQL 不可用: %v", pgErr)
		}
		t.Skipf("本地 PostgreSQL 不可用，跳过测试：%v", pgErr)
	}
	if err := pgDB.Exec("TRUNCATE public.sys_jobs RESTART IDENTITY").Error; err != nil {
		t.Fatalf("清空队列表失败：%v", err)
	}
	return pgDB
}

func TestMain(m *testing.M) {
	code := m.Run()
	if pgDB != nil {
		if sqlDB, err := pgDB.DB(); err == nil {
			_ = sqlDB.Close()
		}
	}
	if pgAdmin != nil {
		_ = pgAdmin.Exec("DROP DATABASE IF EXISTS " + pgName + " WITH (FORCE)").Error
		if sqlDB, err := pgAdmin.DB(); err == nil {
			_ = sqlDB.Close()
		}
	}
	os.Exit(code)
}
