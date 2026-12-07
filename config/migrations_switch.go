package config

import (
	"sync"
	"sync/atomic"

	"go_wp/pkg/logger"
)

var (
	forceMigrations   atomic.Bool
	disableMigrations atomic.Bool
	suppressWorkers   atomic.Bool
)

func ForceMigrations() { forceMigrations.Store(true) }

func DisableMigrations() { disableMigrations.Store(true) }

func forceMigrationsSet(v bool) { forceMigrations.Store(v) }

func SuppressWorkers() { suppressWorkers.Store(true) }

var migrationsSkipLogged sync.Once

func logMigrationsSkipped() {
	migrationsSkipLogged.Do(func() {
		logger.Scene("init").Info("按 database.run_migrations=false 跳过 public/schema 结构与系统数据装载，请确认已用管理连接执行过 -migrate-only")
	})
}

func runMigrationsEnabled(cfg *Config) bool {
	if forceMigrations.Load() {
		return true
	}
	if disableMigrations.Load() {
		return false
	}
	if cfg == nil || cfg.Database.RunMigrations == nil {
		return true
	}
	return *cfg.Database.RunMigrations
}

func RunMigrationsEnabled() bool {
	cfg, err := Current()
	if err != nil {
		return !disableMigrations.Load()
	}
	if runMigrationsEnabled(cfg) {
		return true
	}
	logMigrationsSkipped()
	return false
}
