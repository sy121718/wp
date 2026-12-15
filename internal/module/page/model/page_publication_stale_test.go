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
