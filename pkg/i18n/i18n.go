package i18n

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	"go_wp/pkg/database"
	"go_wp/pkg/logger"
)

const fallbackDefaultLang string = "zh-CN"

var (
	initMu      sync.Mutex
	inited      bool
	defaultLang = fallbackDefaultLang

	defaultCountry  = fallbackDefaultCountry
	defaultCurrency = fallbackDefaultCurrency

	siteLangURLMode = SiteLangURLModeDefaultPlain

	langURLCodeOverrides map[string]string

	valueLoader ValueLoader
)

// Config 声明 i18n 组件启动配置。SyncDefaults 为 nil 时默认开启（true）。
type Config struct {
	AutoRefresh     bool   `yaml:"auto_refresh"`
	RefreshInterval string `yaml:"refresh_interval"`
	SyncDefaults    *bool  `yaml:"sync_defaults"`
}

type initConfig struct {
	autoRefresh     bool
	refreshInterval time.Duration
	syncDefaults    bool
}

func Init(c Config) error {
	cfg, err := parseInitConfig(c)
	if err != nil {
		return err
	}

	initMu.Lock()
	alreadyInited := inited

	defaultLang = fallbackDefaultLang
	siteLangURLMode = SiteLangURLModeDefaultPlain
	langURLCodeOverrides = nil
	initMu.Unlock()

	if !alreadyInited {
		if cfg.syncDefaults {
			db, dbErr := database.GetDB()
			if dbErr != nil {
				return fmt.Errorf("词条种子同步需要数据库: %w", dbErr)
			}
			if _, syncErr := SyncDefaults(context.Background(), db); syncErr != nil {
				return fmt.Errorf("词条种子同步失败: %w", syncErr)
			}
		}
		if err := LoadCache(); err != nil {
			return fmt.Errorf("failed to load i18n cache: %w", err)
		}

		initMu.Lock()
		inited = true
		initMu.Unlock()
	}

	StopAutoRefresh()
	if cfg.autoRefresh {
		StartAutoRefresh(cfg.refreshInterval)
	}

	if err := refreshRuntimeValues(context.Background()); err != nil && errors.Is(err, errNoValueLoader) {
		logger.Info("i18n 全局默认值尚未接入配置源：当前使用代码内常量，装配层注入后立即生效")
	}
	return nil
}

func SetDefaultLang(lang string) {
	initMu.Lock()
	defer initMu.Unlock()
	setDefaultLangLocked(lang)
}

func GetDefaultLang() string {
	initMu.Lock()
	defer initMu.Unlock()
	return defaultLang
}

func GetDefaultCountry() string {
	initMu.Lock()
	defer initMu.Unlock()
	if defaultCountry == "" {
		return fallbackDefaultCountry
	}
	return defaultCountry
}

func GetDefaultCurrency() string {
	initMu.Lock()
	defer initMu.Unlock()
	if defaultCurrency == "" {
		return fallbackDefaultCurrency
	}
	return defaultCurrency
}

func Get(key, lang string) I18nResult {
	lang = strings.TrimSpace(lang)
	if lang == "" {
		lang = GetDefaultLang()
	}
	return cache.Get(key, lang)
}

func GetText(key, lang string) string {
	return Get(key, lang).Value
}

func Reload() error {
	if err := LoadCache(); err != nil {
		return err
	}

	initMu.Lock()
	inited = true
	initMu.Unlock()
	return nil
}

func IsInited() bool {
	initMu.Lock()
	defer initMu.Unlock()
	return inited
}

func Close() error {
	StopAutoRefresh()

	initMu.Lock()
	inited = false
	defaultLang = fallbackDefaultLang
	siteLangURLMode = SiteLangURLModeDefaultPlain
	langURLCodeOverrides = nil

	valueLoader = nil
	initMu.Unlock()
	return nil
}

func setDefaultLangLocked(lang string) {
	lang = strings.TrimSpace(lang)
	if lang == "" {
		defaultLang = fallbackDefaultLang
		return
	}

	defaultLang = lang
}

func parseInitConfig(c Config) (initConfig, error) {
	cfg := initConfig{
		autoRefresh:     c.AutoRefresh,
		refreshInterval: 20 * time.Second,
		syncDefaults:    true,
	}
	if c.SyncDefaults != nil {
		cfg.syncDefaults = *c.SyncDefaults
	}

	if raw := strings.TrimSpace(c.RefreshInterval); raw != "" {
		duration, err := time.ParseDuration(raw)
		if err != nil {
			return initConfig{}, fmt.Errorf("failed to parse i18n refresh interval: %w", err)
		}
		cfg.refreshInterval = duration
	}

	return cfg, nil
}
