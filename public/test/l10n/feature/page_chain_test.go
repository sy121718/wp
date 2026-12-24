package feature

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"
	"gorm.io/gorm"

	l10nservice "go_wp/internal/module/l10n/service"
	"go_wp/pkg/l10n"
	"go_wp/public/test/support"
)

const pageChainDoc = `{
  "settings": {"seo": {"title": "页面标题", "description": "页面描述"}},
  "root": [
    {"id": "hd1", "type": "core.heading", "props": {"text": "关于我们", "subtitle": "副标题"}}
  ]
}`

func seedSiteRow(t *testing.T, db *gorm.DB, projectID, siteID string) {
	t.Helper()
	err := inScope2(t, db, projectID, func(tx *gorm.DB) error {
		return tx.Exec(
			"INSERT INTO sites (id, project_id, code, name, status, is_default, create_time, update_time) "+
				"VALUES (?, ?, 'main', '主站', 'active', true, NOW(), NOW()) "+
				"ON CONFLICT (id) DO NOTHING",
			siteID, projectID,
		).Error
	})
	if err != nil {
		t.Fatalf("准备站点行失败：%v", err)
	}
}

func seedPageRow(t *testing.T, db *gorm.DB, projectID, pageID, doc string) {
	t.Helper()
	siteID := uuid.NewString()
	seedSiteRow(t, db, projectID, siteID)
	err := inScope2(t, db, projectID, func(tx *gorm.DB) error {
		return tx.Exec(
			"INSERT INTO pages (id, project_id, site_id, kind, content_target_type, draft_path, draft_document, create_time, update_time) "+
				"VALUES (?, ?, ?, 'home', 'none', '/', ?::jsonb, NOW(), NOW())",
			pageID, projectID, siteID, doc,
		).Error
	})
	if err != nil {
		t.Fatalf("准备页面行失败：%v", err)
	}
}

// 链路一：页面内联文本的槽位、归属、草稿/已审分离与快照可见性。
func TestPageChainSlotsOwnerDraftAndApproved(t *testing.T) {
	db := support.NewMigratedPGTestDB(t)
	projectID := uuid.NewString()
	otherProjectID := uuid.NewString()
	support.SeedProjectRow(t, db, projectID, "l10n-page")
	support.SeedProjectRow(t, db, otherProjectID, "l10n-page-other")

	pageID := uuid.NewString()
	seedPageRow(t, db, projectID, pageID, pageChainDoc)

	provider := pageL10nProviderForTest(db)
	ctx := context.Background()

	slots := inScope(t, db, projectID, func(tx *gorm.DB) ([]l10n.SourceSlot, error) {
		return provider.Slots(ctx, tx, projectID, pageID)
	})
	byPath := make(map[string]l10n.SourceSlot, len(slots))
	for _, s := range slots {
		byPath[s.Path] = s
	}
	if got := byPath["settings/seo/title"].Text; got != "页面标题" {
		t.Fatalf("应收集到 SEO 标题槽位，实际 %q（全部 %v）", got, byPath)
	}
	if got := byPath["node/hd1/text"].Text; got != "关于我们" {
		t.Fatalf("应收集到节点文本槽位，实际 %q", got)
	}

	err := inScope2(t, db, otherProjectID, func(tx *gorm.DB) error {
		return provider.VerifyOwner(ctx, tx, otherProjectID, pageID)
	})
	if !errors.Is(err, l10n.ErrNotFound) {
		t.Fatalf("跨工程校验应判不存在，实际 %v", err)
	}

	store := l10n.NewStore(db)
	slot := l10nSlot(pageID, "node/hd1/text", "en-US")
	row := inScope(t, db, projectID, func(tx *gorm.DB) (l10n.Row, error) {
		return store.InsertDraftTx(ctx, tx, projectID, slot, l10n.Draft{
			Text: "About us", SourceText: "关于我们", Engine: l10n.EngineManual,
		})
	})

	svc := l10nservice.New(l10nservice.Deps{DB: db})
	before, err := svc.SnapshotFor(ctx, projectID, []l10n.EntityRef{{Type: l10n.EntityPage, ID: pageID}}, []string{"en-US"})
	if err != nil {
		t.Fatalf("取快照失败：%v", err)
	}
	if before.Len() != 0 {
		t.Fatalf("草稿不得进入发布快照，实际 %d 行", before.Len())
	}

	inScope(t, db, projectID, func(tx *gorm.DB) (l10n.Row, error) {
		return store.ApproveDraftTx(ctx, tx, projectID, slot, l10n.Seq{
			RowToken: row.RowToken, Version: row.Version, SourceHash: *row.DraftSourceHash,
		}, "关于我们", l10n.EngineManual, row.UpdateTime)
	})

	after, err := svc.SnapshotFor(ctx, projectID, []l10n.EntityRef{{Type: l10n.EntityPage, ID: pageID}}, []string{"en-US"})
	if err != nil {
		t.Fatalf("取快照失败：%v", err)
	}
	if got := after.Text(l10n.EntityPage, pageID, "node/hd1/text", "en-US"); got != "About us" {
		t.Fatalf("审核后应进入快照，实际 %q", got)
	}
}
