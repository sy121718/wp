package feature

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"
	"time"

	"go_wp/pkg/database"
	"go_wp/pkg/i18n"
	"go_wp/public/lang"
	"go_wp/public/test/support"

	"gorm.io/gorm"
)

func TestAutoRefreshUsesCommittedRevision(t *testing.T) {
	db := support.NewI18nTestDB(t)
	const key = "refreshProbe"
	if err := i18n.SaveEntry(t.Context(), i18n.Entry{Key: key, Lang: "fr-FR", Value: "initial"}); err != nil {
		t.Fatal(err)
	}
	handle, err := database.GetDB()
	if err != nil {
		t.Fatal(err)
	}
	var scans, checks atomic.Int32
	var fail atomic.Bool
	const callback = "test:refresh"
	if err := handle.Callback().Row().Before("gorm:row").Register(callback, func(tx *gorm.DB) {
		switch tx.Statement.Table {
		case "sys_i18n_revision":
			checks.Add(1)
		case "sys_i18n":
			scans.Add(1)
			if fail.Load() {
				tx.AddError(errors.New("模拟词库读取失败"))
			}
		}
	}); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		i18n.StopAutoRefresh()
		if err := handle.Callback().Row().Remove(callback); err != nil {
			t.Error(err)
		}
	})
	wait := func(condition func() bool) {
		t.Helper()
		deadline := time.Now().Add(5 * time.Second)
		for !condition() {
			if time.Now().After(deadline) {
				t.Fatalf("等待刷新超时，检查 %d 次，加载 %d 次，译文 %q", checks.Load(), scans.Load(), i18n.GetText(key, "fr-FR"))
			}
			time.Sleep(time.Millisecond)
		}
	}
	var english atomic.Bool
	i18n.SetValueLoader(func(context.Context) (i18n.RuntimeValues, error) {
		if english.Load() {
			return i18n.RuntimeValues{DefaultLang: lang.LangEnUS, DefaultCurrency: "USD"}, nil
		}
		return i18n.RuntimeValues{DefaultLang: lang.LangZhCN}, nil
	})
	english.Store(true)
	entry := lang.MustLoad().Entries(lang.LangEnUS)[0]
	i18n.StartAutoRefresh(15 * time.Millisecond)
	wait(func() bool { return checks.Load() >= 3 })
	i18n.StopAutoRefresh()
	if scans.Load() != 0 || i18n.GetDefaultCurrency() != "USD" || i18n.TranslatorFor("fr-FR").T(entry.Key, "") != entry.Value {
		t.Fatalf("相同版本应跳过全量扫描并更新默认语言回退，扫描 %d 次", scans.Load())
	}

	// 独立连接模拟另一实例提交；首轮加载失败不能把版本标为已消费。
	if err := db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Table("sys_i18n").Where("item_key = ?", key).Update("item_value", "changed").Error; err != nil {
			return err
		}
		return tx.Table("sys_i18n_revision").Where("id = ?", 1).Update("revision", gorm.Expr("revision + 1")).Error
	}); err != nil {
		t.Fatal(err)
	}
	fail.Store(true)
	i18n.StartAutoRefresh(15 * time.Millisecond)
	wait(func() bool { return scans.Load() > 0 })
	i18n.StopAutoRefresh()
	if got := i18n.GetText(key, "fr-FR"); got != "initial" {
		t.Fatalf("加载失败覆盖旧词条 %q", got)
	}
	fail.Store(false)
	i18n.StartAutoRefresh(15 * time.Millisecond)
	wait(func() bool { return i18n.GetText(key, "fr-FR") == "changed" })
	i18n.StopAutoRefresh()

	if err := db.Table("sys_i18n").Where("item_key = ?", key).Update("item_value", "manual").Error; err != nil {
		t.Fatal(err)
	}
	if err := i18n.Reload(); err != nil {
		t.Fatal(err)
	}
	if got := i18n.GetText(key, "fr-FR"); got != "manual" {
		t.Fatalf("手动强刷未生效 %q", got)
	}
	if err := db.Table("sys_i18n_revision").Where("id = ?", 1).Delete(nil).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Table("sys_i18n").Where("item_key = ?", key).Delete(nil).Error; err != nil {
		t.Fatal(err)
	}
	i18n.StartAutoRefresh(15 * time.Millisecond)
	wait(func() bool { return i18n.GetText(key, "fr-FR") == key })
}
