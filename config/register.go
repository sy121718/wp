package config

import (
	"strings"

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
		Enabled: func(cfg *Config) bool {
			if runMigrationsEnabled(cfg) {
				return true
			}
			logMigrationsSkipped()
			return false
		},
		Init: func(_ *Config) error {
			db, err := database.GetDB()
			if err != nil {
				return err
			}
			return schema.Apply(db)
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
		Critical: false,
		Init: func(cfg *Config) error {
			captcha.Init(&captcha.Config{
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
