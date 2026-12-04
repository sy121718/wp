package feature

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"gorm.io/gorm"

	l10nservice "go_wp/internal/module/l10n/service"
	pagemodel "go_wp/internal/module/page/model"
	"go_wp/pkg/l10n"
	"go_wp/public/test/support"
)

const repeaterPageDoc = `{
  "settings": {"seo": {"title": "页面标题"}},
  "root": [
    {"id": "frm1", "type": "core.form", "props": {"submitLabel": "发送", "fields": [
      {"id": "f-1", "type": "text", "name": "q", "label": "你的问题"},
      {"id": "f-2", "type": "text", "name": "e", "label": "你的邮箱"}
    ]}}
  ]
}`

// 链路二：Repeater 删项后按前缀级联清理，保留其它元素的槽位。
func TestRepeaterSlotPurgeCascade(t *testing.T) {
	db := support.NewMigratedPGTestDB(t)
	projectID := uuid.NewString()
	support.SeedProjectRow(t, db, projectID, "l10n-repeater")

	pageID := uuid.NewString()
	seedPageRow(t, db, projectID, pageID, repeaterPageDoc)

	svc := newPageL10nService(t, db, pagemodel.NewPageModel(db))
	ctx := context.Background()

	for _, in := range []l10nservice.DraftInput{
		{ProjectID: projectID, EntityType: l10n.EntityPage, EntityID: pageID,
			SlotPath: "node/frm1/fields/f-1/label", Lang: "en-US", Text: "Your question"},
		{ProjectID: projectID, EntityType: l10n.EntityPage, EntityID: pageID,
			SlotPath: "node/frm1/fields/f-2/label", Lang: "en-US", Text: "Your email"},
	} {
		if _, err := svc.SaveDraft(ctx, in); err != nil {
			t.Fatalf("写草稿失败 %s: %v", in.SlotPath, err)
		}
	}

	n, err := svc.PurgeSlotPrefix(ctx, projectID, l10n.EntityPage, pageID, "node/frm1/fields/f-2")
	if err != nil {
		t.Fatalf("前缀清理失败：%v", err)
	}
	if n != 1 {
		t.Fatalf("应删除 1 行，实际 %d", n)
	}

	rows := inScope(t, db, projectID, func(tx *gorm.DB) ([]l10n.Row, error) {
		return svc.Model().Rows(ctx, tx, projectID, l10n.Query{EntityType: l10n.EntityPage, EntityIDs: []string{pageID}})
	})
	if len(rows) != 1 || rows[0].SlotPath != "node/frm1/fields/f-1/label" {
		t.Fatalf("删除后应只剩 f-1 槽位，实际 %+v", rows)
	}
}
