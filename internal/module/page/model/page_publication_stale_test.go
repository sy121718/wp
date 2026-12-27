package pagemodel_test

import (
	"context"
	"testing"
	"time"

	"gorm.io/gorm"

	pagemodel "go_wp/internal/module/page/model"
)

func TestPublishedLangClearsStaleOnlyWhenAllLangsAligned(t *testing.T) {
	f := newVersionFixture(t)
	ctx := context.Background()
	pageID := "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa"
	f.insertVersionPage(t, pageID, "/multi")
	if err := f.db.Exec(`UPDATE pages SET stale = true WHERE id = ?`, pageID).Error; err != nil {
		t.Fatalf("置 stale 失败: %v", err)
	}
	inputVersion := f.readInputVersion(t, pageID)
	artZh := "bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbbb"
	artEn := "cccccccc-cccc-4ccc-8ccc-cccccccccccc"
	f.insertVersionArtifact(t, artZh, pageID, 1)
	f.insertVersionArtifact(t, artEn, pageID, 2)

	now := time.Now().UTC()
	if err := f.db.Transaction(func(tx *gorm.DB) error {
		return f.m.MarkPublishedLangTx(ctx, tx, versionProject, pagemodel.PublicationRecord{
			PageID: pageID, Lang: "zh-CN", ActivePath: "/zh/multi",
			ArtifactID: artZh, ArtifactHash: "hash-" + artZh, PublishedAt: now,
			InputVersion: inputVersion,
		}, "zh-CN", "en-US")
	}); err != nil {
		t.Fatalf("发布 zh-CN 失败: %v", err)
	}
	if !f.readStale(t, pageID) {
		t.Fatalf("仅一个语种发布对齐时 pages.stale 必须保持 true")
	}

	if err := f.db.Transaction(func(tx *gorm.DB) error {
		return f.m.MarkPublishedLangTx(ctx, tx, versionProject, pagemodel.PublicationRecord{
			PageID: pageID, Lang: "en-US", ActivePath: "/en/multi",
			ArtifactID: artEn, ArtifactHash: "hash-" + artEn, PublishedAt: now,
			InputVersion: inputVersion,
		}, "zh-CN", "en-US")
	}); err != nil {
		t.Fatalf("发布 en-US 失败: %v", err)
	}
	if f.readStale(t, pageID) {
		t.Fatalf("全部启用语种发布对齐当前 input_version 后 pages.stale 应清除")
	}

	if err := f.m.MarkRebuildFailure(ctx, versionProject, pageID, "build", now); err != nil {
		t.Fatalf("MarkRebuildFailure 失败: %v", err)
	}
	if !f.readStale(t, pageID) {
		t.Fatalf("任一语种构建失败后 pages.stale 必须置 true")
	}
}

func TestFinishRebuildRechecksPublicationAndFailureSnapshot(t *testing.T) {
	f := newVersionFixture(t)
	ctx := context.Background()
	const pageID = "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa"
	const artID = "bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbbb"
	version := f.insertVersionPage(t, pageID, "/retry")
	f.insertVersionArtifact(t, artID, pageID, 1)
	now := time.Now().UTC().Truncate(time.Microsecond)
	langs := []string{"zh-CN", "en-US", "zh-CN"}
	snapshot := func() *pagemodel.PageEntity {
		t.Helper()
		row, err := f.m.GetByID(ctx, pageID, versionProject)
		if err != nil {
			t.Fatal(err)
		}
		return row
	}
	fail := func() *pagemodel.PageEntity {
		t.Helper()
		now = now.Add(time.Second)
		if err := f.m.MarkRebuildFailure(ctx, versionProject, pageID, "build", now); err != nil {
			t.Fatal(err)
		}
		row := snapshot()
		if row.RebuildFailedAt == nil || !row.Stale {
			t.Fatal("缺少失败快照")
		}
		return row
	}
	publish := func(lang string) {
		t.Helper()
		if err := f.db.Transaction(func(tx *gorm.DB) error {
			return f.m.MarkPublishedLangTx(ctx, tx, versionProject, pagemodel.PublicationRecord{
				PageID: pageID, Lang: lang, ActivePath: "/" + lang + "/retry", ArtifactID: artID,
				ArtifactHash: "hash-" + artID, PublishedAt: now, InputVersion: version,
			}, langs...)
		}); err != nil {
			t.Fatal(err)
		}
	}
	finish := func(page *pagemodel.PageEntity, required []string, stale, failed bool) {
		t.Helper()
		if err := f.m.FinishRebuild(ctx, page, required); err != nil {
			t.Fatal(err)
		}
		got := snapshot()
		if got.Stale != stale || (got.RebuildFailedAt != nil) != failed {
			t.Fatalf("重建收尾后 stale=%v failedAt=%v，期望 stale=%v failed=%v", got.Stale, got.RebuildFailedAt, stale, failed)
		}
	}
	first := fail()
	finish(first, nil, true, false)
	partial := fail()
	publish("zh-CN")
	finish(partial, langs, true, false)
	retry := fail()
	publish("zh-CN")
	publish("en-US")
	if !f.readStale(t, pageID) {
		t.Fatal("整批完成前不应提前清掉失败")
	}
	finish(retry, langs, false, false)
	finish(fail(), nil, true, false)
	old := fail()
	newer := fail()
	finish(old, langs, true, true)
	if !snapshot().RebuildFailedAt.Equal(*newer.RebuildFailedAt) {
		t.Fatal("旧重建覆盖了后到的失败")
	}
	if err := f.db.Exec("UPDATE pages SET input_version = input_version + 1, stale = true WHERE id = ?", pageID).Error; err != nil {
		t.Fatal(err)
	}
	finish(newer, langs, true, true)
	finish(snapshot(), langs, true, false)
}
