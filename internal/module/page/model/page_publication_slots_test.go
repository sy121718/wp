package pagemodel_test

import (
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgconn"
	"gorm.io/gorm"

	pagemodel "go_wp/internal/module/page/model"
	"go_wp/public/test/support"
)

func TestPublicationSlotsStayIndependent(t *testing.T) {
	f := newVersionFixture(t)
	ctx := t.Context()
	pageID, liveID, draftID := uuid.NewString(), uuid.NewString(), uuid.NewString()
	version := f.insertVersionPage(t, pageID, "/slots")
	f.insertVersionArtifact(t, liveID, pageID, 1)
	f.insertVersionArtifact(t, draftID, pageID, 2)
	now := time.Now().UTC()
	stage := func(id string, draft int64) {
		t.Helper()
		if err := f.m.TransactionScoped(ctx, versionProject, func(tx *gorm.DB) error {
			return f.m.MarkStagedLangTx(ctx, tx, versionProject, pageID, "en-US", id, "hash-"+id, draft, now)
		}); err != nil {
			t.Fatal(err)
		}
	}
	stage(liveID, 0)
	if _, err := f.m.GetPublication(ctx, pageID, "en-US"); !errors.Is(err, gorm.ErrRecordNotFound) {
		t.Fatalf("仅暂存时不应查到线上版本，实际 %v", err)
	}
	if rows, err := f.m.ListPublicationsByPagesLangs(ctx, []string{pageID}, []string{"en-US"}); err != nil || len(rows) != 0 {
		t.Fatalf("批量发布查询误取暂存版本: %+v err=%v", rows, err)
	}
	if id, err := f.m.PublicationArtifactIDTx(ctx, f.db, pageID, "en-US"); err != nil || id != "" {
		t.Fatalf("回执查询误取暂存产物: %s err=%v", id, err)
	}
	rec := pagemodel.PublicationRecord{
		PageID: pageID, Lang: "en-US", ActivePath: "/en/slots", ArtifactID: liveID, ArtifactHash: "hash-" + liveID,
		PublishedAt: now, InputVersion: version, ReceiptID: 33,
	}
	if err := f.m.TransactionScoped(ctx, versionProject, func(tx *gorm.DB) error {
		return f.m.MarkPublishedLangTx(ctx, tx, versionProject, rec)
	}); err != nil {
		t.Fatal(err)
	}
	stage(draftID, 2)
	if err := f.m.TransactionScoped(ctx, versionProject, func(tx *gorm.DB) error {
		return f.m.MovePublishedLangPathTx(ctx, tx, versionProject, pageID, rec.Lang, "/en/moved")
	}); err != nil {
		t.Fatal(err)
	}
	live, err := f.m.GetPublication(ctx, pageID, rec.Lang)
	if err != nil || live.ArtifactID == nil || *live.ArtifactID != liveID || live.ActivePath != "/en/moved" || live.ReceiptID == nil || *live.ReceiptID != rec.ReceiptID || live.InputVersion != version {
		t.Fatalf("重新构建及路径迁移后线上记录错误: %+v err=%v", live, err)
	}
	staged, err := f.m.GetStaging(ctx, pageID, rec.Lang)
	if err != nil || staged.ArtifactID != draftID || staged.DraftVersion != 2 {
		t.Fatalf("暂存版本错误: %+v err=%v", staged, err)
	}
	// 排除 pages 镜像，检验收集器独立保护两种记录。
	ids, err := f.m.ListProtectedArtifactIDs(ctx, nil)
	if err != nil || !slices.Contains(ids, liveID) || !slices.Contains(ids, draftID) {
		t.Fatalf("回收保护缺失: %v err=%v", ids, err)
	}
	if err := f.m.TransactionScoped(ctx, versionProject, func(tx *gorm.DB) error {
		return f.m.SoftDeleteBatchTx(ctx, tx, versionProject, []string{pageID}, now)
	}); err != nil {
		t.Fatal(err)
	}
	if ids, err := f.m.ListCurrentArtifactIDs(ctx); err != nil || slices.Contains(ids, liveID) || slices.Contains(ids, draftID) {
		t.Fatalf("批量软删残留产物: %v err=%v", ids, err)
	}
}

func TestPublicationSlotConstraints(t *testing.T) {
	db := support.NewMigratedPGTestDB(t)
	now := time.Now().UTC()
	for _, c := range []struct {
		slot, field string
		value       any
	}{
		{"unexpected", "draft_version", 1},
		{"live", "active_path", nil},
		{"live", "published_at", nil},
		{"live", "draft_version", 0},
		{"staged", "artifact_id", nil},
		{"staged", "draft_version", nil},
		{"staged", "receipt_id", 1},
		{"staged", "input_version", 1},
		{"staged", "active_path", "/fake"},
		{"staged", "published_at", now},
	} {
		row := map[string]any{"page_id": uuid.NewString(), "lang": "en-US", "slot": c.slot, "update_time": now}
		if c.slot == "live" {
			row["active_path"] = "/slots"
			row["published_at"] = now
		} else {
			row["artifact_id"] = uuid.NewString()
			row["draft_version"] = 1
		}
		row[c.field] = c.value
		err := db.Table("page_publications").Create(row).Error
		var pgErr *pgconn.PgError
		if !errors.As(err, &pgErr) || pgErr.ConstraintName != "page_publications_slot_check" {
			t.Fatalf("非法记录未触发状态约束: slot=%s %s=%v err=%v", c.slot, c.field, c.value, err)
		}
	}
}
