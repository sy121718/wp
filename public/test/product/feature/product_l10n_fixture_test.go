package feature

import (
	"context"
	"testing"
	"time"

	"gorm.io/gorm"

	"go_wp/pkg/l10n"
	"go_wp/pkg/rls"
)

// seedProductFieldTranslation 直接写一条已审生效的内容译文，模拟运营在翻译中心审核后的状态。
func seedProductFieldTranslation(t *testing.T, db *gorm.DB, projectID, productID, field, lang, source, text string) {
	t.Helper()
	seedFieldTranslation(t, db, projectID, l10n.EntityProduct, productID, field, lang, source, text)
}

// seedFieldTranslation 按实体、槽位与原文哈希写入已审译文。
func seedFieldTranslation(t *testing.T, db *gorm.DB, projectID, entityType, entityID, field, lang, source, text string) {
	t.Helper()
	store := l10n.NewStore(db)
	slot := l10n.Slot{
		EntityType: entityType, EntityID: entityID,
		SlotPath: field, Lang: lang, FieldKind: l10n.KindPlain,
	}
	if entityType == l10n.EntityProduct {
		switch field {
		case "seo/description", "subtitle":
			slot.FieldKind = l10n.KindText
		case "description":
			slot.FieldKind = l10n.KindHTML
		}
	}
	err := rls.InProjectScope(context.Background(), db, projectID, func(tx *gorm.DB) error {
		_, e := store.InsertApprovedTx(context.Background(), tx, projectID, slot, l10n.Approved{
			Text: text, SourceText: source, Engine: l10n.EngineManual, At: time.Now().UTC(),
		})
		return e
	})
	if err != nil {
		t.Fatalf("写入内容译文失败: %v", err)
	}
}
