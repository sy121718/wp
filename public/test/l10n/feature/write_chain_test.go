package feature

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"
	"gorm.io/gorm"

	l10nenums "go_wp/internal/module/l10n/enums"
	l10nservice "go_wp/internal/module/l10n/service"
	pagemodel "go_wp/internal/module/page/model"
	"go_wp/pkg/l10n"
	"go_wp/public/test/support"
)

func newPageL10nService(t *testing.T, db *gorm.DB, pageModel *pagemodel.Model) *l10nservice.Service {
	t.Helper()
	registry := l10n.NewRegistry()
	if err := registry.RegisterProvider(pageL10nProviderForTest(db)); err != nil {
		t.Fatalf("注册 Provider 失败：%v", err)
	}
	return l10nservice.New(l10nservice.Deps{DB: db, Registry: registry})
}

// 链路一（写入口）：归属、白名单、草稿不上线、审核生效、迟到回调、恢复默认。
func TestPageL10nWriteChain(t *testing.T) {
	db := support.NewMigratedPGTestDB(t)
	projectID := uuid.NewString()
	otherProjectID := uuid.NewString()
	support.SeedProjectRow(t, db, projectID, "l10n-write")
	support.SeedProjectRow(t, db, otherProjectID, "l10n-write-other")

	pageID := uuid.NewString()
	seedPageRow(t, db, projectID, pageID, pageChainDoc)

	svc := newPageL10nService(t, db, pagemodel.NewPageModel(db))
	ctx := context.Background()

	// 白名单外的槽位必须被拒。
	_, err := svc.SaveDraft(ctx, l10nservice.DraftInput{
		ProjectID: projectID, EntityType: l10n.EntityPage, EntityID: pageID,
		SlotPath: "node/hd1/missing", Lang: "en-US", Text: "x",
	})
	if !errors.Is(err, l10nenums.Err(l10nenums.ErrInvalidParam)) {
		t.Fatalf("白名单外槽位应被拒，实际 %v", err)
	}

	// 跨工程写同一实体：按归属判不存在。
	_, err = svc.SaveDraft(ctx, l10nservice.DraftInput{
		ProjectID: otherProjectID, EntityType: l10n.EntityPage, EntityID: pageID,
		SlotPath: "node/hd1/text", Lang: "en-US", Text: "x",
	})
	if !errors.Is(err, l10nenums.Err(l10nenums.ErrNoEntity)) {
		t.Fatalf("跨工程写入应判不存在，实际 %v", err)
	}

	row, err := svc.SaveDraft(ctx, l10nservice.DraftInput{
		ProjectID: projectID, EntityType: l10n.EntityPage, EntityID: pageID,
		SlotPath: "node/hd1/text", Lang: "en-US", Text: "About us",
	})
	if err != nil {
		t.Fatalf("写草稿失败：%v", err)
	}
	if row.DraftText == nil || *row.DraftText != "About us" {
		t.Fatalf("草稿未落库：%+v", row)
	}

	snap, err := svc.SnapshotFor(ctx, projectID, []l10n.EntityRef{{Type: l10n.EntityPage, ID: pageID}}, []string{"en-US"})
	if err != nil {
		t.Fatalf("取快照失败：%v", err)
	}
	if snap.Len() != 0 {
		t.Fatalf("草稿不得进入发布快照，实际 %d 行", snap.Len())
	}

	// 再写一次草稿让版本前进，之后用旧版本审核必须被丢弃。
	row2, err := svc.SaveDraft(ctx, l10nservice.DraftInput{
		ProjectID: projectID, EntityType: l10n.EntityPage, EntityID: pageID,
		SlotPath: "node/hd1/text", Lang: "en-US", Text: "About us v2",
		ExpectedVersion: row.Version,
	})
	if err != nil {
		t.Fatalf("二次写草稿失败：%v", err)
	}
	_, err = svc.ApproveDraft(ctx, l10nservice.ApproveInput{
		ProjectID: projectID, EntityType: l10n.EntityPage, EntityID: pageID,
		SlotPath: "node/hd1/text", Lang: "en-US", ExpectedVersion: row.Version,
	})
	if !errors.Is(err, l10nenums.Err(l10nenums.ErrConflict)) {
		t.Fatalf("旧版本审核应冲突，实际 %v", err)
	}

	if _, err = svc.ApproveDraft(ctx, l10nservice.ApproveInput{
		ProjectID: projectID, EntityType: l10n.EntityPage, EntityID: pageID,
		SlotPath: "node/hd1/text", Lang: "en-US", ExpectedVersion: row2.Version,
	}); err != nil {
		t.Fatalf("审核失败：%v", err)
	}

	snap, err = svc.SnapshotFor(ctx, projectID, []l10n.EntityRef{{Type: l10n.EntityPage, ID: pageID}}, []string{"en-US"})
	if err != nil {
		t.Fatalf("取快照失败：%v", err)
	}
	if got := snap.Text(l10n.EntityPage, pageID, "node/hd1/text", "en-US"); got != "About us v2" {
		t.Fatalf("审核后应生效，实际 %q", got)
	}

	// AI 草稿被人工草稿挡下：先写人工草稿，再以 AI 引擎写同槽位。
	aiRow, err := svc.SaveDraft(ctx, l10nservice.DraftInput{
		ProjectID: projectID, EntityType: l10n.EntityPage, EntityID: pageID,
		SlotPath: "settings/seo/title", Lang: "en-US", Text: "Manual title",
	})
	if err != nil {
		t.Fatalf("写人工草稿失败：%v", err)
	}
	_, err = svc.SaveDraft(ctx, l10nservice.DraftInput{
		ProjectID: projectID, EntityType: l10n.EntityPage, EntityID: pageID,
		SlotPath: "settings/seo/title", Lang: "en-US", Text: "AI title",
		Engine: l10n.EngineAI, JobID: "job-1", ExpectedVersion: aiRow.Version,
	})
	if !errors.Is(err, l10nenums.Err(l10nenums.ErrConflict)) {
		t.Fatalf("AI 不得覆盖人工草稿，实际 %v", err)
	}

	if err = svc.RestoreDefault(ctx, projectID, l10n.EntityPage, pageID, "node/hd1/text", "en-US"); err != nil {
		t.Fatalf("恢复默认失败：%v", err)
	}
	snap, err = svc.SnapshotFor(ctx, projectID, []l10n.EntityRef{{Type: l10n.EntityPage, ID: pageID}}, []string{"en-US"})
	if err != nil {
		t.Fatalf("取快照失败：%v", err)
	}
	if snap.Has(l10n.EntityPage, pageID, "node/hd1/text", "en-US") {
		t.Fatal("恢复默认后槽位不应再有译文")
	}
}
