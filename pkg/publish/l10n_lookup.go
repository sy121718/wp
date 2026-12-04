package publish

import "sort"

// Text 按实体与槽位取冻结译文；未命中返回空串。
func (s *L10nSnapshot) Text(entityType, entityID, slotPath, lang string) string {
	if s == nil || len(s.Rows) == 0 {
		return ""
	}
	want := L10nRow{EntityType: entityType, EntityID: entityID, SlotPath: slotPath, Lang: lang}
	idx := sort.Search(len(s.Rows), func(i int) bool {
		return !lessL10nRow(s.Rows[i], want)
	})
	if idx >= len(s.Rows) || !sameL10nKey(s.Rows[idx], want) {
		return ""
	}
	return s.Rows[idx].Text
}

// Row 取冻结行（含 SourceHash），供调用方判定译文是否随原文失效。
func (s *L10nSnapshot) Row(entityType, entityID, slotPath, lang string) (L10nRow, bool) {
	if s == nil || len(s.Rows) == 0 {
		return L10nRow{}, false
	}
	want := L10nRow{EntityType: entityType, EntityID: entityID, SlotPath: slotPath, Lang: lang}
	idx := sort.Search(len(s.Rows), func(i int) bool {
		return !lessL10nRow(s.Rows[i], want)
	})
	if idx >= len(s.Rows) || !sameL10nKey(s.Rows[idx], want) {
		return L10nRow{}, false
	}
	return s.Rows[idx], true
}

// Has 判断槽位是否有冻结译文。
func (s *L10nSnapshot) Has(entityType, entityID, slotPath, lang string) bool {
	return s.Text(entityType, entityID, slotPath, lang) != ""
}

func sameL10nKey(a, b L10nRow) bool {
	return a.EntityType == b.EntityType && a.EntityID == b.EntityID &&
		a.SlotPath == b.SlotPath && a.Lang == b.Lang
}
