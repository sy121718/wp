package feature

import (
	"context"
	"strconv"
	"testing"

	"github.com/spf13/viper"
	"gorm.io/gorm"

	"go_wp/pkg/database"
	"go_wp/pkg/i18n"
	"go_wp/public/lang"
	"go_wp/public/test/support"
)

// bindGlobalDB 把 pkg/i18n 的全局库句柄指向当前测试库（运营写入路径走全局句柄）。
func bindGlobalDB(t *testing.T, db *gorm.DB) {
	t.Helper()
	var name string
	if err := db.Raw("SELECT current_database()").Scan(&name).Error; err != nil {
		t.Fatalf("读取测试库名失败：%v", err)
	}
	port, err := strconv.Atoi(support.DefaultPGPort)
	if err != nil {
		t.Fatalf("解析测试库端口失败：%v", err)
	}
	cfg := viper.New()
	cfg.Set("database.driver", "postgres")
	cfg.Set("database.dbname", name)
	cfg.Set("database.host", support.DefaultPGHost)
	cfg.Set("database.port", port)
	cfg.Set("database.user", support.DefaultPGUser)
	cfg.Set("database.password", support.DefaultPGPassword)
	cfg.Set("database.max_idle_conns", 1)
	cfg.Set("database.max_open_conns", 2)
	i18n.SetSeed(lang.MustLoad())
	if err := database.Init(cfg); err != nil {
		t.Fatalf("初始化全局数据库句柄失败：%v", err)
	}
	t.Cleanup(func() {
		if err := database.Close(); err != nil {
			t.Fatalf("关闭全局数据库句柄失败：%v", err)
		}
	})
}

func seedPairCount(t *testing.T) int {
	t.Helper()
	seed, err := lang.Load()
	if err != nil {
		t.Fatalf("加载内嵌种子失败：%v", err)
	}
	total := 0
	for _, code := range seed.Langs() {
		total += len(seed.Entries(code))
	}
	return total
}

func TestSyncDefaultsFillsEmptyTableAndIsIdempotent(t *testing.T) {
	db := support.NewMigratedPGTestDB(t)
	ctx := context.Background()

	if err := db.Exec("DELETE FROM sys_i18n").Error; err != nil {
		t.Fatalf("清空词条失败：%v", err)
	}
	if err := db.Exec("DELETE FROM sys_i18n_seed_state").Error; err != nil {
		t.Fatalf("清空种子水位失败：%v", err)
	}

	res, err := i18n.SyncDefaults(ctx, db)
	if err != nil {
		t.Fatalf("空库同步词条失败：%v", err)
	}

	want := seedPairCount(t)
	var got int64
	if err := db.Table("sys_i18n").Count(&got).Error; err != nil {
		t.Fatalf("统计词条失败：%v", err)
	}
	if got != int64(want) {
		t.Fatalf("词条行数 = %d，期望 %d", got, want)
	}
	if res.Inserted != want {
		t.Fatalf("Inserted = %d，期望 %d", res.Inserted, want)
	}

	var nonSeed int64
	if err := db.Table("sys_i18n").Where("seeded = ?", false).Count(&nonSeed).Error; err != nil {
		t.Fatalf("统计非种子行失败：%v", err)
	}
	if nonSeed != 0 {
		t.Fatalf("空库同步后非种子行 = %d，期望 0", nonSeed)
	}

	again, err := i18n.SyncDefaults(ctx, db)
	if err != nil {
		t.Fatalf("第二次同步失败：%v", err)
	}
	if again.Changed() {
		t.Fatalf("第二次同步不应改动词条：%+v", again)
	}
}

func TestSyncDefaultsProtectsCustomizedValueButSyncsMetadata(t *testing.T) {
	db := support.NewMigratedPGTestDB(t)
	ctx := context.Background()
	bindGlobalDB(t, db)

	seed, err := lang.Load()
	if err != nil {
		t.Fatalf("加载内嵌种子失败：%v", err)
	}
	entries := seed.Entries(lang.LangZhCN)
	if len(entries) == 0 {
		t.Fatal("内嵌种子没有中文词条")
	}
	want := entries[0]
	const customizedValue = "运营改过的译文"

	if err := i18n.UpdateEntry(ctx, i18n.Entry{Key: want.Key, Lang: lang.LangZhCN, Value: customizedValue}); err != nil {
		t.Fatalf("运营改译文失败：%v", err)
	}
	if err := db.Table("sys_i18n").Where("item_key = ? AND lang = ?", want.Key, lang.LangZhCN).
		Update("scope", lang.ScopeSiteUI).Error; err != nil {
		t.Fatalf("构造过期代码元数据失败：%v", err)
	}

	if _, err := i18n.SyncDefaults(ctx, db); err != nil {
		t.Fatalf("同步失败：%v", err)
	}

	var row struct {
		Value      string `gorm:"column:item_value"`
		Scope      string `gorm:"column:scope"`
		Customized bool   `gorm:"column:customized"`
		Seeded     bool   `gorm:"column:seeded"`
	}
	if err := db.Table("sys_i18n").Select("item_value", "scope", "customized", "seeded").
		Where("item_key = ? AND lang = ?", want.Key, lang.LangZhCN).Take(&row).Error; err != nil {
		t.Fatalf("读回词条失败：%v", err)
	}
	if row.Value != customizedValue {
		t.Fatalf("译文 = %q，期望保留运营值 %q", row.Value, customizedValue)
	}
	if !row.Customized {
		t.Fatal("运营改过的词条应标记 customized=true")
	}
	if !row.Seeded {
		t.Fatal("种子词条应保持 seeded=true")
	}
	if row.Scope != want.Scope {
		t.Fatalf("scope = %q，期望随种子同步为 %q", row.Scope, want.Scope)
	}

	restored, err := i18n.RestoreDefault(ctx, want.Key, lang.LangZhCN)
	if err != nil {
		t.Fatalf("恢复默认失败：%v", err)
	}
	if restored != want.Value {
		t.Fatalf("恢复默认返回 %q，期望出厂值 %q", restored, want.Value)
	}
	if err := db.Table("sys_i18n").Select("item_value", "customized").
		Where("item_key = ? AND lang = ?", want.Key, lang.LangZhCN).Take(&row).Error; err != nil {
		t.Fatalf("读回词条失败：%v", err)
	}
	if row.Value != want.Value || row.Customized {
		t.Fatalf("恢复默认后 = %q customized=%v，期望出厂值与 customized=false", row.Value, row.Customized)
	}
}

func TestSyncDefaultsCleansRetiredKeysAndDetachesCustomizedOnes(t *testing.T) {
	db := support.NewMigratedPGTestDB(t)
	ctx := context.Background()

	insert := func(key string, customized bool) {
		t.Helper()
		if err := db.Exec(
			"INSERT INTO sys_i18n (item_key, lang, item_value, http_code, status, scope, customized, seeded, create_time, update_time) "+
				"VALUES (?, ?, ?, 200, 1, ?, ?, true, NOW(), NOW())",
			key, lang.LangZhCN, "运营词条", lang.ScopeAdminUI, customized,
		).Error; err != nil {
			t.Fatalf("插入测试词条失败：%v", err)
		}
	}
	insert("zzRetired", false)
	insert("zzKeep", true)

	if _, err := i18n.SyncDefaults(ctx, db); err != nil {
		t.Fatalf("同步失败：%v", err)
	}

	var retired int64
	if err := db.Table("sys_i18n").Where("item_key = ?", "zzRetired").Count(&retired).Error; err != nil {
		t.Fatalf("统计退役词条失败：%v", err)
	}
	if retired != 0 {
		t.Fatalf("退出种子且未被改过的行应被清理，实际剩 %d 行", retired)
	}

	var kept struct {
		Seeded bool   `gorm:"column:seeded"`
		Value  string `gorm:"column:item_value"`
	}
	if err := db.Table("sys_i18n").Select("seeded", "item_value").
		Where("item_key = ? AND lang = ?", "zzKeep", lang.LangZhCN).Take(&kept).Error; err != nil {
		t.Fatalf("读回保留词条失败：%v", err)
	}
	if kept.Seeded {
		t.Fatal("退出种子但被改过的行应降级为运营词条（seeded=false）")
	}
	if kept.Value != "运营词条" {
		t.Fatalf("运营词条译文 = %q，期望保留", kept.Value)
	}
}

func TestClassifySeedMarksOperatorEditsOnly(t *testing.T) {
	db := support.NewMigratedPGTestDB(t)
	ctx := context.Background()

	seed, err := lang.Load()
	if err != nil {
		t.Fatalf("加载内嵌种子失败：%v", err)
	}
	entries := seed.Entries(lang.LangZhCN)
	if len(entries) < 2 {
		t.Fatal("内嵌种子中文词条不足两条")
	}
	edited, untouched := entries[0], entries[1]

	if err := db.Exec("DELETE FROM sys_i18n_seed_state").Error; err != nil {
		t.Fatalf("清空种子水位失败：%v", err)
	}
	if err := db.Table("sys_i18n").Where("item_key = ? AND lang = ?", edited.Key, lang.LangZhCN).
		Update("item_value", "运营改过的译文").Error; err != nil {
		t.Fatalf("构造运营译文失败：%v", err)
	}
	if err := db.Table("sys_i18n").Where("id > 0").Updates(map[string]any{"customized": true, "seeded": false}).Error; err != nil {
		t.Fatalf("重置分类标记失败：%v", err)
	}

	baseline := map[string]map[string]string{lang.LangZhCN: {}}
	for _, e := range entries {
		baseline[lang.LangZhCN][e.Key] = e.Value
	}

	res, err := i18n.ClassifySeed(ctx, db, baseline)
	if err != nil {
		t.Fatalf("首次分类失败：%v", err)
	}
	if res.AlreadyDone {
		t.Fatal("水位已清空，不应报告已完成")
	}
	if res.Scanned == 0 {
		t.Fatal("首次分类没有扫描到任何行")
	}

	readFlags := func(key string) (customized, seeded bool) {
		t.Helper()
		var row struct {
			Customized bool `gorm:"column:customized"`
			Seeded     bool `gorm:"column:seeded"`
		}
		if err := db.Table("sys_i18n").Select("customized", "seeded").
			Where("item_key = ? AND lang = ?", key, lang.LangZhCN).Take(&row).Error; err != nil {
			t.Fatalf("读回 %s 失败：%v", key, err)
		}
		return row.Customized, row.Seeded
	}

	if customized, seeded := readFlags(edited.Key); !customized || !seeded {
		t.Fatalf("运营改过的词条应 customized=true seeded=true，实际 %v/%v", customized, seeded)
	}
	if customized, seeded := readFlags(untouched.Key); customized || !seeded {
		t.Fatalf("未改过的词条应 customized=false seeded=true，实际 %v/%v", customized, seeded)
	}

	again, err := i18n.ClassifySeed(ctx, db, baseline)
	if err != nil {
		t.Fatalf("重复分类失败：%v", err)
	}
	if !again.AlreadyDone {
		t.Fatal("重复执行必须报告已完成且不重新分类")
	}
}

func TestVerifySeedReportsScopeDrift(t *testing.T) {
	db := support.NewMigratedPGTestDB(t)
	ctx := context.Background()

	seed, err := lang.Load()
	if err != nil {
		t.Fatalf("加载内嵌种子失败：%v", err)
	}
	entries := seed.Entries(lang.LangZhCN)
	if len(entries) == 0 {
		t.Fatal("内嵌种子没有中文词条")
	}
	target := entries[0]

	diffs, err := i18n.VerifySeed(ctx, db)
	if err != nil {
		t.Fatalf("对账失败：%v", err)
	}
	if len(diffs) != 0 {
		t.Fatalf("模板库应与内嵌种子一致，实际差异 %d 处", len(diffs))
	}

	if err := db.Table("sys_i18n").Where("item_key = ? AND lang = ?", target.Key, lang.LangZhCN).
		Update("scope", lang.ScopeSiteUI).Error; err != nil {
		t.Fatalf("构造 scope 漂移失败：%v", err)
	}
	diffs, err = i18n.VerifySeed(ctx, db)
	if err != nil {
		t.Fatalf("对账失败：%v", err)
	}
	if len(diffs) != 1 || diffs[0].Kind != "scope" || diffs[0].Key != target.Key {
		t.Fatalf("期望恰好一处 scope 漂移，实际 %+v", diffs)
	}
}
