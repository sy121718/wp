package publish

import "testing"

func TestL10nSnapshotNormalizesAndDigests(t *testing.T) {
	rows := []L10nRow{
		{EntityType: "page", EntityID: "p1", SlotPath: "node/a/heading", Lang: "en-US", FieldKind: "plain", Text: "Title", SourceHash: "aa"},
		{EntityType: "page", EntityID: "p1", SlotPath: "node/a/heading", Lang: "en-US", FieldKind: "plain", Text: "Title", SourceHash: "aa"},
		{EntityType: "block", EntityID: "b1", SlotPath: "node/c/body", Lang: "en-US", FieldKind: "text", Text: "Body", SourceHash: "bb"},
	}
	s := NewL10nSnapshot(rows)
	if s.Len() != 2 {
		t.Fatalf("去重后应为 2 行，实际 %d", s.Len())
	}
	if s.Rows[0].EntityType != "block" {
		t.Fatalf("应按实体类型排序，首行为 %s", s.Rows[0].EntityType)
	}
	if s.Digest == "" || s.Digest != s.Hash() {
		t.Fatalf("摘要应稳定：digest=%s hash=%s", s.Digest, s.Hash())
	}

	changed := NewL10nSnapshot([]L10nRow{
		{EntityType: "page", EntityID: "p1", SlotPath: "node/a/heading", Lang: "en-US", FieldKind: "plain", Text: "Title 2", SourceHash: "aa"},
	})
	if changed.Digest == s.Digest {
		t.Fatal("文本变化必须改变摘要")
	}
}

func TestL10nSnapshotDropsDraftOnlyRows(t *testing.T) {
	s := NewL10nSnapshot([]L10nRow{
		{EntityType: "page", EntityID: "p1", SlotPath: "s", Lang: "en-US", FieldKind: "plain", Text: "", SourceHash: "aa"},
	})
	if s != nil {
		t.Fatalf("空文本行不得进入快照: %+v", s)
	}
}

func TestPublicationPlanCarriesL10nSnapshot(t *testing.T) {
	plan := PublicationPlan{
		SiteLangs:   []string{"zh-CN", "en-US"},
		DefaultLang: "zh-CN",
		I18n:        &I18nSnapshot{Revision: 7, Digest: "dd"},
		L10n:        NewL10nSnapshot([]L10nRow{{EntityType: "page", EntityID: "p1", SlotPath: "s", Lang: "en-US", FieldKind: "plain", Text: "x", SourceHash: "h"}}),
	}
	n := plan.Normalize()
	if n.L10n == nil || n.L10n.Len() != 1 {
		t.Fatalf("Normalize 应保留 L10n 快照: %+v", n.L10n)
	}
	if n.I18n == nil || n.I18n.Revision != 7 {
		t.Fatalf("Normalize 应保留 I18n 快照: %+v", n.I18n)
	}
	if plan.L10n.Len() != 1 || n.L10n.Rows[0].Text != "x" {
		t.Fatal("Normalize 不得丢失行内容")
	}
	if plan.Hash() == "" {
		t.Fatal("计划摘要不应为空")
	}
}
