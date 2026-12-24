package feature

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"
	"gorm.io/gorm"

	l10nenums "go_wp/internal/module/l10n/enums"
	l10nservice "go_wp/internal/module/l10n/service"
	"go_wp/pkg/l10n"
	"go_wp/pkg/publish"
	"go_wp/public/test/support"
)

const presentationDoc = `{"root": [
  {"id": "hd1", "type": "core.heading", "props": {"text": "商品详情"}}
]}`

func seedPresentationRow(t *testing.T, db *gorm.DB, projectID, instanceID, doc string) {
	t.Helper()
	siteID := uuid.NewString()
	seedSiteRow(t, db, projectID, siteID)
	templateID := uuid.NewString()
	err := inScope2(t, db, projectID, func(tx *gorm.DB) error {
		if err := tx.Exec(
			"INSERT INTO content_templates (id, project_id, name, entity_type, draft_document, create_time, update_time) "+
				"VALUES (?, ?, 'l10n-template', 'product', '{}'::jsonb, NOW(), NOW())",
			templateID, projectID,
		).Error; err != nil {
			return err
		}
		return tx.Exec(
			"INSERT INTO presentation_instances (id, project_id, site_id, entity_type, entity_id, url_path, template_id, override_document, render_mode, create_time, update_time) "+
				"VALUES (?, ?, ?, 'product', ?, ?, ?, ?::jsonb, 'document', NOW(), NOW())",
			instanceID, projectID, siteID, uuid.NewString(), "/p/demo", templateID, doc,
		).Error
	})
	if err != nil {
		t.Fatalf("准备展示实例失败：%v", err)
	}
}

func newPresentationL10nService(t *testing.T, db *gorm.DB) *l10nservice.Service {
	t.Helper()
	registry := l10n.NewRegistry()
	if err := registry.RegisterProvider(presentationL10nProviderForTest(db)); err != nil {
		t.Fatalf("注册 Provider 失败：%v", err)
	}
	return l10nservice.New(l10nservice.Deps{DB: db, Registry: registry})
}

// 链路四：展示实例的槽位、草稿不上线、快照冻结、并发版本冲突与跨工程隔离。
func TestPresentationL10nPublishChain(t *testing.T) {
	db := support.NewMigratedPGTestDB(t)
	projectID := uuid.NewString()
	otherProjectID := uuid.NewString()
	support.SeedProjectRow(t, db, projectID, "l10n-pres")
	support.SeedProjectRow(t, db, otherProjectID, "l10n-pres-other")

	instanceID := uuid.NewString()
	seedPresentationRow(t, db, projectID, instanceID, presentationDoc)

	svc := newPresentationL10nService(t, db)
	ctx := context.Background()
	ref := l10n.EntityRef{Type: l10n.EntityPresentation, ID: instanceID}

	if _, err := svc.SaveDraft(ctx, l10nservice.DraftInput{
		ProjectID: otherProjectID, EntityType: ref.Type, EntityID: instanceID,
		SlotPath: "node/hd1/text", Lang: "en-US", Text: "x",
	}); !errors.Is(err, l10nenums.Err(l10nenums.ErrNoEntity)) {
		t.Fatalf("跨工程写入应判不存在，实际 %v", err)
	}

	draft, err := svc.SaveDraft(ctx, l10nservice.DraftInput{
		ProjectID: projectID, EntityType: ref.Type, EntityID: instanceID,
		SlotPath: "node/hd1/text", Lang: "en-US", Text: "Product detail",
	})
	if err != nil {
		t.Fatalf("写草稿失败：%v", err)
	}

	// 并发版本冲突：同一预期版本只能成功一次。
	if _, err := svc.SaveDraft(ctx, l10nservice.DraftInput{
		ProjectID: projectID, EntityType: ref.Type, EntityID: instanceID,
		SlotPath: "node/hd1/text", Lang: "en-US", Text: "Again", ExpectedVersion: 0,
	}); !errors.Is(err, l10nenums.Err(l10nenums.ErrConflict)) {
		t.Fatalf("同一版本二次写入应冲突，实际 %v", err)
	}

	snap, err := svc.SnapshotFor(ctx, projectID, []l10n.EntityRef{ref}, []string{"en-US"})
	if err != nil {
		t.Fatalf("取快照失败：%v", err)
	}
	if snap.Len() != 0 {
		t.Fatalf("草稿不得进入发布快照，实际 %d 行", snap.Len())
	}

	if _, err := svc.ApproveDraft(ctx, l10nservice.ApproveInput{
		ProjectID: projectID, EntityType: ref.Type, EntityID: instanceID,
		SlotPath: "node/hd1/text", Lang: "en-US", ExpectedVersion: draft.Version,
	}); err != nil {
		t.Fatalf("审核失败：%v", err)
	}

	snap, err = svc.SnapshotFor(ctx, projectID, []l10n.EntityRef{ref}, []string{"en-US"})
	if err != nil {
		t.Fatalf("取快照失败：%v", err)
	}
	if got := snap.Text(ref.Type, instanceID, "node/hd1/text", "en-US"); got != "Product detail" {
		t.Fatalf("审核后应生效，实际 %q", got)
	}

	// 发布计划冻结：两次 Normalize 摘要一致，且快照行完整保留。
	plan := publish.PublicationPlan{L10n: snap}
	plan.Normalize()
	hash := plan.Hash()
	plan.Normalize()
	if plan.Hash() != hash || plan.L10n == nil || plan.L10n.Len() != 1 {
		t.Fatalf("发布计划快照不稳定：hash=%s->%s", hash, plan.Hash())
	}
}
