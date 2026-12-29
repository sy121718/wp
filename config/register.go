package config

import (
	"fmt"
	"strings"

	"gorm.io/gorm"

	"go_wp/pkg/auth"
	"go_wp/pkg/cache"
	"go_wp/pkg/captcha"
	"go_wp/pkg/casbin"
	"go_wp/pkg/database"
	"go_wp/pkg/i18n"
	pkglogger "go_wp/pkg/logger"
	"go_wp/pkg/queue"
	"go_wp/pkg/seo"
	"go_wp/pkg/storage/upload"
	pkgvalidate "go_wp/pkg/validate"
	"go_wp/public/lang"
	"go_wp/public/schema"
)

type runtimeComponent struct {
	Name     string
	Critical bool
	Enabled  func(cfg *Config) bool
	Init     func(cfg *Config) error
	Ready    func() error
	Close    func() error
}

var runtimeComponents = []runtimeComponent{
	{
		Name:     "logger",
		Critical: true,
		Init: func(cfg *Config) error {
			return pkglogger.Init(cfg.Log)
		},
		Ready: pkglogger.Ready,
		Close: pkglogger.Close,
	},
	{
		Name:     "validate",
		Critical: true,
		Init: func(_ *Config) error {
			return pkgvalidate.RegisterCustomRules()
		},
	},
	{
		Name:     "database",
		Critical: true,
		Init: func(cfg *Config) error {
			return database.Init(cfg.Database)
		},
		Ready: database.Ready,
		Close: database.Close,
	},
	{
		Name:     "migrations",
		Critical: true,
		Init: func(cfg *Config) error {
			db, err := database.GetDB()
			if err != nil {
				return err
			}
			if runMigrationsEnabled(cfg) {
				return schema.Apply(db)
			}
			// 禁用启动迁移时仍必须只读校验数据库水位，防止旧库/错库带着流量启动（FW-007）。
			logMigrationsSkipped()
			return verifySchemaWatermark(db)
		},
	},
	{
		Name: "casbin",
		Enabled: func(cfg *Config) bool {
			return cfg.Casbin.Enabled
		},
		Init: func(_ *Config) error {
			return casbin.Init()
		},
		Ready: casbin.Ready,
		Close: casbin.Close,
	},
	{
		Name:     "i18n",
		Critical: true,
		Init: func(cfg *Config) error {
			// 出厂词条资源在 public/lang（go:embed），解析与同步归 pkg/i18n；
			// 依赖方向 public -> pkg，因此由组合根把种子注入进来（AGENTS.md 不变量 8）。
			i18n.SetSeed(lang.MustLoad())
			return i18n.Init(cfg.I18n)
		},
		Ready: i18n.Ready,
		Close: i18n.Close,
	},
	{
		Name:     "cache",
		Critical: true,
		Enabled: func(cfg *Config) bool {
			return cfg.Redis.Enabled
		},
		Init: func(cfg *Config) error {
			return cache.Init(cfg.Redis)
		},
		Ready: cache.Ready,
		Close: cache.Close,
	},
	{
		Name:     "auth",
		Critical: true,
		Init: func(cfg *Config) error {
			if err := auth.Init(cfg.Auth); err != nil {
				return err
			}
			return auth.RequireSessionStorage()
		},
		Ready: auth.Ready,
		Close: auth.Close,
	},
	{
		Name:     "upload",
		Critical: true,
		Enabled: func(cfg *Config) bool {
			return cfg.Upload.Enabled
		},
		Init:  initUpload,
		Ready: upload.Ready,
		Close: upload.Close,
	},
	{
		Name: "queue",
		Enabled: func(cfg *Config) bool {
			return cfg.Queue.Enabled
		},
		Init: func(cfg *Config) error {
			qCfg := cfg.Queue
			if suppressWorkers.Load() {
				qCfg.RunWorker = false
			}
			qCfg.DeferWorkerStart = true
			return queue.Init(qCfg)
		},
		Ready: queue.Ready,
		Close: queue.Close,
	},
	{
		Name:     "captcha",
		Critical: true,
		Init: func(cfg *Config) error {
			var images *captcha.SharedImages
			if cfg.Server.RiskShared {
				client, err := cache.GetRedis()
				if err != nil {
					return err
				}
				images, err = captcha.NewSharedImages(client, cfg.App.Secret)
				if err != nil {
					return err
				}
			}
			captcha.Init(&captcha.Config{SharedImages: images,
				Length:     cfg.Captcha.Length,
				ExpireTime: cfg.Captcha.ExpireTime,
				Width:      cfg.Captcha.Width,
				Height:     cfg.Captcha.Height,
			})
			return nil
		},
		Close: captcha.Close,
	},
}

func initUpload(cfg *Config) error {
	uCfg := cfg.Upload
	if strings.TrimSpace(uCfg.BaseURL) == "" && seo.SiteBaseURL() != "" {
		uCfg.BaseURL = seo.SiteBaseURL()
	}
	return upload.Init(uCfg)
}

// verifySchemaWatermark 在禁用自动迁移时只读核验 sys_baseline 水位与当前 schema.Digest() 一致。
// 缺表、空表、无读取权限或摘要不匹配均返回清晰错误，拒绝启动接流量。
func verifySchemaWatermark(db *gorm.DB) error {
	if db == nil {
		return fmt.Errorf("数据库水位校验失败: 数据库句柄为空")
	}
	if db.Dialector == nil || db.Dialector.Name() != "postgres" {
		return nil
	}
	var exists bool
	if err := db.Raw("SELECT to_regclass('public.sys_baseline') IS NOT NULL").Scan(&exists).Error; err != nil {
		return fmt.Errorf("数据库水位校验失败（无法检查 public.sys_baseline 是否存在）: %w", err)
	}
	if !exists {
		return fmt.Errorf("数据库水位校验失败：缺少 public.sys_baseline 表，请先用管理连接执行 -migrate-only 或 scripts/schema-adopt.sh")
	}
	var rows []struct {
		Version        string
		ManifestSHA256 string
	}
	if err := db.Raw("SELECT version, manifest_sha256 FROM public.sys_baseline ORDER BY id DESC LIMIT 1").Scan(&rows).Error; err != nil {
		return fmt.Errorf("数据库水位校验失败（无法读取 public.sys_baseline，请确认应用角色具备 SELECT 权限）: %w", err)
	}
	if len(rows) == 0 {
		return fmt.Errorf("数据库水位校验失败：public.sys_baseline 为空，请先用管理连接执行 -migrate-only 或 scripts/schema-adopt.sh")
	}
	wantDigest := schema.Digest()
	gotDigest := strings.TrimSpace(rows[0].ManifestSHA256)
	if gotDigest != wantDigest {
		return fmt.Errorf("数据库水位不匹配，拒绝启动：库登记 %s (%s)，当前程序要求 %s (%s)；请先执行受控升级并刷新水位",
			rows[0].Version, gotDigest, schema.Version(), wantDigest)
	}
	pkglogger.Scene("init").
		With("version", rows[0].Version).
		Info("只读校验数据库水位通过（database.run_migrations=false）")
	return nil
}
