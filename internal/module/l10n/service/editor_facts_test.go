package l10nservice

import (
	l10ndto "go_wp/internal/module/l10n/dto"
	"slices"
	"testing"
)

func TestEditorFactsPreserveLanguagesAndSlotCounts(t *testing.T) {
	got := editorLanguages("", []string{"en", "zh", "de"}, "")
	if got.DefaultLang != "en" || got.Lang != "zh" || !slices.Equal(got.TargetLangs, []string{"zh", "de"}) {
		t.Fatalf("目标语言错误：%+v", got)
	}
	got = editorLanguages("en", []string{"en"}, "")
	if len(got.TargetLangs) != 0 || got.Lang != "en" {
		t.Fatalf("单语言事实错误：%+v", got)
	}
	slots := editorSlots([]SlotView{{Path: "a", Synced: true}, {Path: "b", Missing: true}, {Path: "c", Stale: true, ApprovedSource: "旧标题"}}, map[string][]l10ndto.Suggestion{"c": {{SourceText: "标题", Text: "Title"}}})
	if slots.Synced != 1 || slots.Todo != 2 || len(slots.Rows) != 3 || slots.Rows[2].ApprovedSource != "旧标题" || len(slots.Rows[2].Suggestions) != 1 || slots.Rows[2].Suggestions[0].Text != "Title" {
		t.Fatalf("槽位事实错误：%+v", slots)
	}
}
