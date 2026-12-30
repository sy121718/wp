package i18n

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"

	"go_wp/pkg/database"
	"go_wp/pkg/lifecycle"
	"go_wp/pkg/logger"
)

// refreshStop 是 lifecycle.PeriodicTask 返回的停止函数；
// 周期刷新不再自建 goroutine + ticker + WaitGroup，统一走 pkg/lifecycle。
var (
	refreshMu   sync.Mutex
	refreshStop func()
)

func LoadCache() error {
	return loadCache(context.Background(), true)
}

func loadCache(ctx context.Context, force bool) error {
	cache.writeMu.Lock()
	defer cache.writeMu.Unlock()

	db, err := database.GetDB()
	if err != nil {
		return fmt.Errorf("获取数据库实例失败: %w", err)
	}

	db = db.WithContext(ctx)
	// 先读版本再加载。中途有其他实例提交，也只登记旧版本，下一轮仍会刷新。
	revision, err := readRevision(db)
	if err != nil {
		return fmt.Errorf("读取词库修订号失败: %w", err)
	}
	if !force && revision > 0 && cache.revision == revision {
		prev := cache.snapshot()
		if def := GetDefaultLang(); prev.defaultLang != def {
			next := *prev
			next.version++
			next.defaultLang = def
			next.merged = buildMerged(next.byLang, def)
			cache.snap.Store(&next)
		}
		return nil
	}
	var rows []translationRow

	err = db.Table("sys_i18n").
		Select("item_key", "lang", "item_value AS value", "http_code").
		Where("status = ?", 1).
		Scan(&rows).Error
	if err != nil {
		return err
	}

	byLang, newHttpCodes := indexTranslations(rows, CurrentSeed())
	cache.replaceLocked(byLang, newHttpCodes, revision)
	logger.WithFields(map[string]any{
		"languages": len(byLang),
		"records":   len(rows),
		"version":   cache.GetVersion(),
	}).Info("i18n 缓存加载完成")
	return nil
}

type translationRow struct {
	ItemKey  string `gorm:"column:item_key"`
	Lang     string
	Value    string
	HttpCode *int
}

func indexTranslations(rows []translationRow, seed *Seed) (map[string]map[string]string, map[string]int) {
	// 按语言一次建表，避免为每个 key 各分配一张只有两项的小表。
	counts := make(map[string]int)
	// Get 缺省返回 200。只为出现过其他状态码的 key 留槽，包含显式的零值。
	codes := make(map[string]int)
	for _, r := range rows {
		counts[r.Lang]++
		if r.HttpCode != nil && *r.HttpCode != 200 {
			codes[r.ItemKey] = 0
		}
	}
	byLang := make(map[string]map[string]string, len(counts))
	for lang, count := range counts {
		byLang[lang] = make(map[string]string, count)
	}
	for _, r := range rows {
		// 数据库始终决定词条是否存在及其内容，仅复用字节完全相同的出厂字符串。
		if seed != nil {
			if orig := seed.entry(r.Lang, r.ItemKey); orig != nil {
				r.ItemKey = orig.Key
				if r.Value == orig.Value {
					r.Value = orig.Value
				}
			}
		}
		byLang[r.Lang][r.ItemKey] = r.Value
		// 不同语言状态码冲突时仍取首次非零值，包含先出现的 200。
		if code, tracked := codes[r.ItemKey]; tracked && r.HttpCode != nil && code == 0 {
			codes[r.ItemKey] = *r.HttpCode
		}
	}
	return byLang, codes
}

// StartAutoRefresh 用 lifecycle.PeriodicTask 驱动周期刷新。
//
// 首轮立即检查修订号，配置源独立刷新。
func StartAutoRefresh(interval time.Duration) {
	if interval <= 0 {
		interval = 20 * time.Second
	}

	refreshMu.Lock()
	defer refreshMu.Unlock()

	if refreshStop != nil {
		return
	}

	refreshStop = lifecycle.PeriodicTask{
		Interval: interval,
		Round: func(ctx context.Context) {
			if err := refreshRuntimeValues(ctx); err != nil && !errors.Is(err, errNoValueLoader) {
				logger.Error(err, "i18n 全局默认值刷新失败")
			}
			if err := loadCache(ctx, false); err != nil {
				logger.Error(err, "i18n 自动刷新失败")
			}
		},
		OnPanic: func(recovered any) {
			logger.Error(fmt.Errorf("自动刷新轮次 panic: %v", recovered), "i18n 自动刷新 panic")
		},
	}.Start(context.Background())

	logger.WithFields(map[string]any{"interval": interval.String()}).Info("i18n 自动刷新已启动")
}

// StopAutoRefresh 取消周期刷新，并等待在途一轮结束（PeriodicTask 内部保证）。
func StopAutoRefresh() {
	refreshMu.Lock()
	stop := refreshStop
	refreshStop = nil
	refreshMu.Unlock()

	if stop == nil {
		return
	}

	stop()
	logger.Info("i18n 自动刷新已停止")
}

func ValidateReady() error {
	if !IsInited() {
		return fmt.Errorf("i18n 未初始化")
	}
	return nil
}

func Ready() error {
	return ValidateReady()
}
