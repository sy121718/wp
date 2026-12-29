package feature

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"gorm.io/gorm"

	"go_wp/pkg/i18n"
	"go_wp/public/lang"
	"go_wp/public/test/support"
)

type dictionaryRevision struct {
	Revision       int64
	UpdateTime     time.Time
	Manifest       string `gorm:"column:manifest_sha256"`
	ClassifiedAt   time.Time
	SeedUpdateTime time.Time
}

func dictionaryState(t *testing.T, db *gorm.DB) dictionaryRevision {
	t.Helper()
	var state dictionaryRevision
	if err := db.Table("sys_i18n_revision").Where("id = 1").Take(&state).Error; err != nil {
		t.Fatal(err)
	}
	return state
}

func clearSeedState(t *testing.T, db *gorm.DB) {
	t.Helper()
	result := db.Table("sys_i18n_revision").Where("id = 1").UpdateColumns(map[string]any{
		"manifest_sha256": nil, "classified_at": nil, "seed_update_time": nil,
	})
	if result.Error != nil || result.RowsAffected != 1 {
		t.Fatalf("清空种子水位失败，影响 %d 行，错误 %v", result.RowsAffected, result.Error)
	}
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
	clearSeedState(t, db)
	before := dictionaryState(t, db)

	res, err := i18n.SyncDefaults(ctx, db)
	if err != nil {
		t.Fatalf("空库同步词条失败：%v", err)
	}

	after := dictionaryState(t, db)
	if after.Revision != before.Revision+1 || res.Revision != after.Revision || after.Manifest != lang.MustLoad().DigestOf() || after.ClassifiedAt.IsZero() || after.SeedUpdateTime.IsZero() {
		t.Fatalf("首次同步应在原版本基础上建立水位，得到 %+v -> %+v", before, after)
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
	if again.Changed() || again.Revision != after.Revision || dictionaryState(t, db) != after {
		t.Fatalf("第二次同步不应改动词条、版本或水位：%+v", again)
	}
}

func TestSyncDefaultsProtectsCustomizedValueButSyncsMetadata(t *testing.T) {
	db := support.NewI18nTestDB(t)
	ctx := context.Background()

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

	clearSeedState(t, db)
	before := dictionaryState(t, db)
	if err := db.Table("sys_i18n").Where("item_key = ? AND lang = ?", edited.Key, lang.LangZhCN).
		Update("item_value", "运营改过的译文").Error; err != nil {
		t.Fatalf("构造运营译文失败：%v", err)
	}
	if err := db.Table("sys_i18n").Where("id > 0").Updates(map[string]any{"customized": true, "seeded": false}).Error; err != nil {
		t.Fatalf("重置分类标记失败：%v", err)
	}

	if _, err := i18n.SyncDefaults(ctx, db); !errors.Is(err, i18n.ErrSeedNotClassified) {
		t.Fatalf("未完成首次分类的非空库必须拒绝同步，得到 %v", err)
	}
	if _, err := i18n.AcceptSeed(ctx, db); !errors.Is(err, i18n.ErrSeedNotClassified) {
		t.Fatalf("显式接受不能跳过首次分类，得到 %v", err)
	}
	if got := dictionaryState(t, db); got != before {
		t.Fatalf("拒绝后不应写入水位 %+v", got)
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

	after := dictionaryState(t, db)
	if after.Revision != before.Revision || !after.UpdateTime.Equal(before.UpdateTime) || after.Manifest != seed.DigestOf() || after.ClassifiedAt.IsZero() || after.SeedUpdateTime.IsZero() {
		t.Fatalf("首次分类只应改变种子水位，得到 %+v -> %+v", before, after)
	}
	again, err := i18n.ClassifySeed(ctx, db, baseline)
	if err != nil {
		t.Fatalf("重复分类失败：%v", err)
	}
	if !again.AlreadyDone || dictionaryState(t, db) != after {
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

func TestSyncDefaultsRequiresExplicitDigestAcceptance(t *testing.T) {
	db := support.NewI18nTestDB(t)
	ctx := t.Context()
	seed := lang.MustLoad()
	entry := seed.Entries(lang.LangZhCN)[0]
	const customized = "运营专用译文"
	if err := i18n.UpdateEntry(ctx, i18n.Entry{Key: entry.Key, Lang: lang.LangZhCN, Value: customized}); err != nil {
		t.Fatal(err)
	}
	if err := i18n.SaveEntry(ctx, i18n.Entry{Key: entry.Key, Lang: "fr-FR", Value: "Traduit"}); err != nil {
		t.Fatal(err)
	}
	if err := db.Table("sys_i18n").Where("item_key = ? AND lang = ?", entry.Key, lang.LangEnUS).Delete(nil).Error; err != nil {
		t.Fatal(err)
	}
	old := strings.Repeat("a", 64)
	if err := db.Table("sys_i18n_revision").Where("id = 1").Update("manifest_sha256", old).Error; err != nil {
		t.Fatal(err)
	}
	before := dictionaryState(t, db)
	if _, err := i18n.SyncDefaults(ctx, db); !errors.Is(err, i18n.ErrSeedDigestMismatch) {
		t.Fatalf("未接受新摘要时必须拒绝同步，得到 %v", err)
	}
	if _, err := i18n.GetEntry(ctx, entry.Key, lang.LangEnUS); !errors.Is(err, i18n.ErrEntryNotFound) {
		t.Fatalf("拒绝后不得补写缺失词条 %v", err)
	}
	if again, err := i18n.ClassifySeed(ctx, db, nil); err != nil || !again.AlreadyDone || dictionaryState(t, db) != before {
		t.Fatalf("重复分类不能代替接受新摘要，得到 %+v %v", again, err)
	}
	if msg, err := i18n.AcceptSeed(ctx, db); err != nil || !strings.Contains(msg, old[:12]) || !strings.Contains(msg, seed.DigestOf()[:12]) {
		t.Fatalf("应报告原摘要与新摘要，得到 %q %v", msg, err)
	}
	accepted := dictionaryState(t, db)
	if accepted.Manifest != seed.DigestOf() || !accepted.ClassifiedAt.Equal(before.ClassifiedAt) || !accepted.SeedUpdateTime.After(before.SeedUpdateTime) ||
		accepted.Revision != before.Revision || !accepted.UpdateTime.Equal(before.UpdateTime) {
		t.Fatalf("接受摘要不应重置分类时间或改动版本，得到 %+v -> %+v", before, accepted)
	}
	synced, err := i18n.SyncDefaults(ctx, db)
	if err != nil || synced.Inserted != 1 || synced.Revision != before.Revision+1 {
		t.Fatalf("切换后应补齐缺失词条并增加一次版本 %+v %v", synced, err)
	}
	after := dictionaryState(t, db)
	if after.Manifest != accepted.Manifest || !after.ClassifiedAt.Equal(accepted.ClassifiedAt) || !after.SeedUpdateTime.Equal(accepted.SeedUpdateTime) {
		t.Fatalf("版本自增覆盖了种子水位 %+v -> %+v", accepted, after)
	}
	for code, value := range map[string]string{lang.LangZhCN: customized, "fr-FR": "Traduit"} {
		got, err := i18n.GetEntry(ctx, entry.Key, code)
		if err != nil || got.Value != value || !got.Customized {
			t.Fatalf("同步不得覆盖运营译文或额外语言，得到 %+v %v", got, err)
		}
	}
}

// 已分类时 ClassifySeed 只持有同步顾问锁，不更新词条或版本行。
// 使用独立的运营写连接，证明它在接触词条前也受这把锁约束。
func TestSeedClassificationSerializesOperatorWrites(t *testing.T) {
	db := support.NewI18nTestDB(t)
	ctx := t.Context()
	entry := lang.MustLoad().Entries(lang.LangZhCN)[0]
	change := i18n.Entry{Key: entry.Key, Lang: lang.LangZhCN, Value: "等待同步锁"}
	before := dictionaryState(t, db)
	err := db.Transaction(func(tx *gorm.DB) error {
		check, err := i18n.ClassifySeed(ctx, tx, nil)
		if err != nil {
			return err
		}
		if !check.AlreadyDone {
			return errors.New("测试库应已完成分类")
		}
		wait, cancel := context.WithTimeout(ctx, 500*time.Millisecond)
		defer cancel()
		if err := i18n.UpdateEntry(wait, change); err == nil || !errors.Is(wait.Err(), context.DeadlineExceeded) {
			return errors.New("分类同步锁未释放前不应完成运营写入")
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	got, err := i18n.GetEntry(ctx, entry.Key, lang.LangZhCN)
	if err != nil || got.Value != entry.Value || dictionaryState(t, db) != before {
		t.Fatalf("锁等待失败后不应变更词条或版本 %+v %v", got, err)
	}
	if err := i18n.UpdateEntry(ctx, change); err != nil {
		t.Fatal(err)
	}
	if got := i18n.GetText(entry.Key, lang.LangZhCN); got != change.Value || dictionaryState(t, db).Revision != before.Revision+1 {
		t.Fatalf("释放锁后应保存并刷新缓存，得到 %q", got)
	}
}

func TestSeedSyncFailureRollsBackWatermark(t *testing.T) {
	db := support.NewMigratedPGTestDB(t)
	if err := db.Table("sys_i18n").Where("id > 0").Delete(nil).Error; err != nil {
		t.Fatal(err)
	}
	clearSeedState(t, db)
	before := dictionaryState(t, db)
	const probe = "test:fail_seed_insert"
	failure := errors.New("模拟种子词条写入失败")
	if err := db.Callback().Create().After("gorm:create").Register(probe, func(tx *gorm.DB) {
		if tx.Statement.Table == "sys_i18n" && tx.RowsAffected > 0 {
			if err := tx.AddError(failure); !errors.Is(err, failure) {
				t.Errorf("未能注入写入错误 %v", err)
			}
		}
	}); err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := db.Callback().Create().Remove(probe); err != nil {
			t.Error(err)
		}
	}()
	if _, err := i18n.SyncDefaults(t.Context(), db); !errors.Is(err, failure) {
		t.Fatalf("同步应保留词条写入错误，得到 %v", err)
	}
	var count int64
	if err := db.Table("sys_i18n").Count(&count).Error; err != nil {
		t.Fatal(err)
	}
	if count != 0 || dictionaryState(t, db) != before {
		t.Fatalf("失败后词条和水位必须同时回滚，剩余 %d 行", count)
	}
}
