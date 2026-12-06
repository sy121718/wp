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

	"github.com/spf13/viper"
)

type runtimeComponent struct {
	Name     string
	Critical bool
	Enabled  func(cfg *viper.Viper) bool
	Init     func(cfg *viper.Viper) error
	Ready    func() error
	Close    func() error
}

var runtimeComponents = []runtimeComponent{
	{
		Name:     "logger",
		Critical: true,
		Init:     pkglogger.Init,
		Ready:    pkglogger.Ready,
		Close:    pkglogger.Close,
	},
	{
		Name:     "validate",
		Critical: true,
		Init: func(_ *viper.Viper) error {
			return pkgvalidate.RegisterCustomRules()
		},
	},
	{
		Name:     "database",
		Critical: true,
		Init:     database.Init,
		Ready:    database.Ready,
		Close:    database.Close,
	},
	{

		Name:     "migrations",
		Critical: true,
		Enabled: func(cfg *viper.Viper) bool {
			if runMigrationsEnabled(cfg) {
				return true
			}
			logMigrationsSkipped()
			return false
		},
		Init: func(_ *viper.Viper) error {
			db, err := database.GetDB()
			if err != nil {
				return err
			}
			return schema.Apply(db)
		},
	},
	{
		Name: "casbin",
		Enabled: func(cfg *viper.Viper) bool {
			return cfg.GetBool("casbin.enabled")
		},
		Init:  casbin.Init,
		Ready: casbin.Ready,
		Close: casbin.Close,
	},
	{
		Name:     "i18n",
		Critical: true,
		Init: func(cfg *viper.Viper) error {
			// 出厂词条资源在 public/lang（go:embed），解析与同步归 pkg/i18n；
			// 依赖方向 public -> pkg，因此由组合根把种子注入进来（AGENTS.md 不变量 8）。
			i18n.SetSeed(lang.MustLoad())
			return i18n.Init(cfg)
		},
		Ready: i18n.Ready,
		Close: i18n.Close,
	},
	{

		Name:     "cache",
		Critical: true,
		Enabled: func(cfg *viper.Viper) bool {
			return cfg.GetBool("redis.enabled")
		},
		Init:  cache.Init,
		Ready: cache.Ready,
		Close: cache.Close,
	},
	{
		Name:     "auth",
		Critical: true,
		Init: func(cfg *viper.Viper) error {
			if err := auth.Init(cfg); err != nil {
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
		Enabled: func(cfg *viper.Viper) bool {
			return cfg.GetBool("upload.enabled")
		},
		Init:  initUpload,
		Ready: upload.Ready,
		Close: upload.Close,
	},
	{
		Name: "queue",
		Enabled: func(cfg *viper.Viper) bool {
			return cfg.GetBool("queue.enabled")
		},
		Init:  queue.Init,
		Ready: queue.Ready,
		Close: queue.Close,
	},
	{
		Name:     "captcha",
		Critical: false,
		Init: func(cfg *viper.Viper) error {
			captcha.Init(&captcha.Config{
				Length:     cfg.GetInt("captcha.length"),
				ExpireTime: cfg.GetDuration("captcha.expire_time"),
				Width:      cfg.GetInt("captcha.width"),
				Height:     cfg.GetInt("captcha.height"),
			})
			return nil
		},
		Close: captcha.Close,
	},
}

func initUpload(cfg *viper.Viper) error {
	if strings.TrimSpace(cfg.GetString("upload.base_url")) == "" && seo.SiteBaseURL() != "" {
		cfg.Set("upload.base_url", seo.SiteBaseURL())
	}
	return upload.Init(cfg)
}
