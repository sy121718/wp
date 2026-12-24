package feature

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"gorm.io/gorm"

	l10ndto "go_wp/internal/module/l10n/dto"
	l10nservice "go_wp/internal/module/l10n/service"
	"go_wp/pkg/l10n"
	"go_wp/public/test/support"
)

// newCenterService 装出翻译中心需要的目录 + Provider（组合根接线的同构最小版）。
func newCenterService(t *testing.T, db *gorm.DB) *l10nservice.Service {
	t.Helper()
	registry := l10n.NewRegistry()
	if err := registry.RegisterProvider(pageL10nProviderForTest(db)); err != nil {
		t.Fatalf("注册 Provider 失败：%v", err)
	}
	dir := l10nservice.NewDirectory()
	if err := dir.Register(l10n.EntityPage, pageL10nDirectoryForTest(db)); err != nil {
		t.Fatalf("注册实体目录失败：%v", err)
	}
	return l10nservice.New(l10nservice.Deps{DB: db, Registry: registry, Directory: dir})
}

// 翻译中心：从没翻译过的实体也要出现在列表里，完成度按真实槽位算。
func TestCenterListsEntitiesWithCompletion(t *testing.T) {
	db := support.NewMigratedPGTestDB(t)
	projectID := uuid.NewString()
	support.SeedProjectRow(t, db, projectID, "l10n-center")

	siteID := uuid.NewString()
	seedSiteRow(t, db, projectID, siteID)
	translatedID := uuid.NewString()
	seedPageRowWithPath(t, db, projectID, siteID, translatedID, "/translated", pageChainDoc)
	emptyID := uuid.NewString()
	seedPageRowWithPath(t, db, projectID, siteID, emptyID, "/empty", pageChainDoc)

	svc := newCenterService(t, db)
	ctx := context.Background()

	row, err := svc.SaveDraft(ctx, l10nservice.DraftInput{
		ProjectID: projectID, EntityType: l10n.EntityPage, EntityID: translatedID,
		SlotPath: "settings/seo/title", Lang: "en-US", Text: "Page title",
	})
	if err != nil {
		t.Fatalf("写草稿失败：%v", err)
	}
	if _, err := svc.ApproveDraft(ctx, l10nservice.ApproveInput{
		ProjectID: projectID, EntityType: l10n.EntityPage, EntityID: translatedID,
		SlotPath: "settings/seo/title", Lang: "en-US",
		ExpectedVersion: row.Version, ExpectedSourceHash: derefStr(row.DraftSourceHash),
	}); err != nil {
		t.Fatalf("审核失败：%v", err)
	}

	res, err := svc.ListEntities(ctx, l10ndto.ListReq{
		ProjectID: projectID, EntityType: l10n.EntityPage, Lang: "en-US", Limit: 20,
	})
	if err != nil {
		t.Fatalf("列举实体失败：%v", err)
	}
	if len(res.Items) != 2 {
		t.Fatalf("应列出全部 2 个页面（含无译文的），实际 %d", len(res.Items))
	}
	var translated, empty *l10ndto.EntityRowView
	for i := range res.Items {
		switch res.Items[i].ID {
		case translatedID:
			translated = &res.Items[i]
		case emptyID:
			empty = &res.Items[i]
		}
	}
	if translated == nil || empty == nil {
		t.Fatalf("列表缺少实体：%+v", res.Items)
	}
	if translated.Synced != 1 || translated.Missing != translated.Slots-1 {
		t.Fatalf("已翻译页完成度不符：%+v", *translated)
	}
	if empty.Synced != 0 || empty.Missing != empty.Slots {
		t.Fatalf("未翻译页应全部缺译：%+v", *empty)
	}

	missingOnly, err := svc.ListEntities(ctx, l10ndto.ListReq{
		ProjectID: projectID, EntityType: l10n.EntityPage, Lang: "en-US", Limit: 20, Sync: "missing",
	})
	if err != nil {
		t.Fatalf("按缺译筛选失败：%v", err)
	}
	if len(missingOnly.Items) != 2 {
		t.Fatalf("两页都还有缺译槽位，筛选后应仍为 2，实际 %d", len(missingOnly.Items))
	}
	syncedOnly, err := svc.ListEntities(ctx, l10ndto.ListReq{
		ProjectID: projectID, EntityType: l10n.EntityPage, Lang: "en-US", Limit: 20, Sync: "synced",
	})
	if err != nil {
		t.Fatalf("按已同步筛选失败：%v", err)
	}
	if len(syncedOnly.Items) != 0 {
		t.Fatalf("没有页面的全部槽位都同步，筛选应为空，实际 %d", len(syncedOnly.Items))
	}
}

// 翻译中心：详情给原文与译文对照，草稿不进入 approved 一列。
func TestCenterDetailSeparatesDraftFromApproved(t *testing.T) {
	db := support.NewMigratedPGTestDB(t)
	projectID := uuid.NewString()
	support.SeedProjectRow(t, db, projectID, "l10n-center-detail")
	pageID := uuid.NewString()
	seedPageRow(t, db, projectID, pageID, pageChainDoc)

	svc := newCenterService(t, db)
	ctx := context.Background()

	detail, err := svc.EntityDetailOf(ctx, projectID, l10n.EntityPage, pageID, "en-US")
	if err != nil {
		t.Fatalf("读详情失败：%v", err)
	}
	titleSlot := findSlot(t, detail.Slots, "settings/seo/title")
	if !titleSlot.Missing || titleSlot.Source != "页面标题" {
		t.Fatalf("未翻译槽位应缺译且带原文：%+v", titleSlot)
	}

	if _, err := svc.SaveDraft(ctx, l10nservice.DraftInput{
		ProjectID: projectID, EntityType: l10n.EntityPage, EntityID: pageID,
		SlotPath: "settings/seo/title", Lang: "en-US", Text: "Draft title",
	}); err != nil {
		t.Fatalf("写草稿失败：%v", err)
	}
	detail, err = svc.EntityDetailOf(ctx, projectID, l10n.EntityPage, pageID, "en-US")
	if err != nil {
		t.Fatalf("读详情失败：%v", err)
	}
	titleSlot = findSlot(t, detail.Slots, "settings/seo/title")
	if titleSlot.Approved != "" || titleSlot.Draft != "Draft title" || !titleSlot.Missing {
		t.Fatalf("草稿不得进入生效列：%+v", titleSlot)
	}
}

// 翻译中心：同源文的历史译文给出记忆建议，套用后写进草稿。
func TestCenterTranslationMemorySuggestion(t *testing.T) {
	db := support.NewMigratedPGTestDB(t)
	projectID := uuid.NewString()
	support.SeedProjectRow(t, db, projectID, "l10n-center-tm")
	siteID := uuid.NewString()
	seedSiteRow(t, db, projectID, siteID)
	sourceID := uuid.NewString()
	seedPageRowWithPath(t, db, projectID, siteID, sourceID, "/source", pageChainDoc)
	targetID := uuid.NewString()
	seedPageRowWithPath(t, db, projectID, siteID, targetID, "/target", pageChainDoc)

	svc := newCenterService(t, db)
	ctx := context.Background()

	row, err := svc.SaveDraft(ctx, l10nservice.DraftInput{
		ProjectID: projectID, EntityType: l10n.EntityPage, EntityID: sourceID,
		SlotPath: "settings/seo/title", Lang: "en-US", Text: "Page title",
	})
	if err != nil {
		t.Fatalf("写草稿失败：%v", err)
	}
	if _, err := svc.ApproveDraft(ctx, l10nservice.ApproveInput{
		ProjectID: projectID, EntityType: l10n.EntityPage, EntityID: sourceID,
		SlotPath: "settings/seo/title", Lang: "en-US",
		ExpectedVersion: row.Version, ExpectedSourceHash: derefStr(row.DraftSourceHash),
	}); err != nil {
		t.Fatalf("审核失败：%v", err)
	}

	suggestions, err := svc.MemoryFor(ctx, projectID, l10n.EntityPage, targetID, "settings/seo/title", "en-US")
	if err != nil {
		t.Fatalf("读翻译记忆失败：%v", err)
	}
	if len(suggestions) != 1 || suggestions[0].Text != "Page title" {
		t.Fatalf("应命中 1 条记忆，实际 %+v", suggestions)
	}

	draft, err := svc.ApplyTranslationMemory(ctx, l10nservice.DraftInput{
		ProjectID: projectID, EntityType: l10n.EntityPage, EntityID: targetID,
		SlotPath: "settings/seo/title", Lang: "en-US",
	})
	if err != nil {
		t.Fatalf("套用记忆失败：%v", err)
	}
	if draft.DraftText == nil || *draft.DraftText != "Page title" {
		t.Fatalf("套用后应写进草稿：%+v", draft)
	}
	if draft.ApprovedText != nil {
		t.Fatalf("套用记忆不得直接生效：%+v", draft)
	}
}

func findSlot(t *testing.T, slots []l10nservice.SlotView, path string) l10nservice.SlotView {
	t.Helper()
	for _, slot := range slots {
		if slot.Path == path {
			return slot
		}
	}
	t.Fatalf("槽位不存在：%s", path)
	return l10nservice.SlotView{}
}

func derefStr(v *string) string {
	if v == nil {
		return ""
	}
	return *v
}
