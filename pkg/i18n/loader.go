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
	db, err := database.GetDB()
	if err != nil {
		return fmt.Errorf("获取数据库实例失败: %w", err)
	}

	var rows []struct {
		ItemKey  string `gorm:"column:item_key"`
		Lang     string
		Value    string
		HttpCode *int
	}

	err = db.Table("sys_i18n").
		Select("item_key", "lang", "item_value AS value", "http_code").
		Where("status = ?", 1).
		Scan(&rows).Error
	if err != nil {
		return err
	}

	newData := make(map[string]map[string]string)
	newHttpCodes := make(map[string]int)

	for _, r := range rows {
		if newData[r.ItemKey] == nil {
			newData[r.ItemKey] = make(map[string]string)
		}
		newData[r.ItemKey][r.Lang] = r.Value

		if r.HttpCode != nil && newHttpCodes[r.ItemKey] == 0 {
			newHttpCodes[r.ItemKey] = *r.HttpCode
		}
	}

	cache.Update(newData, newHttpCodes)
	logger.WithFields(map[string]any{
		"keys":    len(newData),
		"records": len(rows),
		"version": cache.GetVersion(),
	}).Info("i18n 缓存加载完成")
	return nil
}

// StartAutoRefresh 用 lifecycle.PeriodicTask 驱动周期刷新。
//
// 行为与旧手写 ticker 的差异只有两点，都是修正：首轮立即执行（启动即最新，
// LoadCache 幂等），以及单轮 panic 被收敛成日志而不是打挂进程。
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
			if err := LoadCache(); err != nil {
				logger.Error(err, "i18n 自动刷新失败")
			}
			if err := refreshRuntimeValues(ctx); err != nil && !errors.Is(err, errNoValueLoader) {
				logger.Error(err, "i18n 全局默认值刷新失败")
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
