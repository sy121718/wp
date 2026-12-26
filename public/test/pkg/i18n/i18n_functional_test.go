package i18n_test

import (
	"context"
	"testing"
	"time"

	"gorm.io/gorm"

	"go_wp/pkg/i18n"
	"go_wp/public/test/support"
)

func newRefreshProbe(t *testing.T) *gorm.DB {
	t.Helper()
	db := support.NewI18nTestDB(t)
	if err := db.Exec(`INSERT INTO sys_i18n(item_key,lang,item_value) VALUES
 ('zzRefreshProbe','zh-CN','初始中文'),('zzRefreshProbe','en-US','Initial english')`).Error; err != nil {
		t.Fatalf("写入 i18n 测试数据失败: %v", err)
	}
	return db
}

func TestI18nInitUsesConfigAndAutoRefresh(t *testing.T) {
	db := newRefreshProbe(t)
	i18nCfg := i18n.Config{AutoRefresh: true, RefreshInterval: "20ms"}

	stubDefaultLang(t, "en-US")
	if err := i18n.Init(i18nCfg); err != nil {
		t.Fatalf("初始化 i18n 失败: %v", err)
	}

	if got := i18n.GetDefaultLang(); got != "en-US" {
		t.Fatalf("默认语言不正确: got=%s want=%s", got, "en-US")
	}

	if got := i18n.GetText("zzRefreshProbe", ""); got != "Initial english" {
		t.Fatalf("默认语言文案不正确: got=%s want=%s", got, "Initial english")
	}

	if err := db.Table("sys_i18n").
		Where("item_key = ? AND lang = ?", "zzRefreshProbe", "en-US").
		Update("item_value", "Operation refreshed").Error; err != nil {
		t.Fatalf("更新 i18n 数据失败: %v", err)
	}

	waitForText(t, func() string {
		return i18n.GetText("zzRefreshProbe", "")
	}, "Operation refreshed")
}

func TestI18nReinitAppliesLatestRuntimeConfig(t *testing.T) {
	db := newRefreshProbe(t)
	i18nCfg := i18n.Config{AutoRefresh: true, RefreshInterval: "20ms"}

	if err := i18n.Init(i18nCfg); err != nil {
		t.Fatalf("首次初始化 i18n 失败: %v", err)
	}

	stubDefaultLang(t, "en-US")

	if err := i18n.Init(i18n.Config{AutoRefresh: false}); err != nil {
		t.Fatalf("重初始化 i18n 失败: %v", err)
	}

	if got := i18n.GetDefaultLang(); got != "en-US" {
		t.Fatalf("重初始化后默认语言不正确: got=%s want=%s", got, "en-US")
	}

	if got := i18n.GetText("zzRefreshProbe", ""); got != "Initial english" {
		t.Fatalf("重初始化后默认语言文案不正确: got=%s want=%s", got, "Initial english")
	}

	if err := db.Table("sys_i18n").
		Where("item_key = ? AND lang = ?", "zzRefreshProbe", "en-US").
		Update("item_value", "Updated by auto refresh").Error; err != nil {
		t.Fatalf("更新 i18n 数据失败: %v", err)
	}

	time.Sleep(200 * time.Millisecond)

	if got := i18n.GetText("zzRefreshProbe", ""); got != "Initial english" {
		t.Fatalf("关闭自动刷新后不应更新缓存: got=%s want=%s", got, "Initial english")
	}
}

func waitForText(t *testing.T, getter func() string, expected string) {
	t.Helper()

	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if getter() == expected {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}

	t.Fatalf("等待 i18n 自动刷新超时: want=%s got=%s", expected, getter())
}

func stubDefaultLang(t *testing.T, lang string) {
	t.Helper()
	i18n.SetValueLoader(func(context.Context) (i18n.RuntimeValues, error) {
		return i18n.RuntimeValues{DefaultLang: lang}, nil
	})
}
