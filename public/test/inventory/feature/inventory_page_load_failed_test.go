package feature

import (
	"testing"
)

func TestPageErrI18nSeeded(t *testing.T) {
	f := newInvFixture(t)
	if f == nil {
		return
	}
	keys := []string{
		"tplDepsMiss",
		"uiInternalErr",
	}
	for _, lang := range []string{"zh-CN", "en-US"} {
		var n int64
		if err := f.db.Raw("SELECT COUNT(*) FROM sys_i18n WHERE lang = ? AND item_key IN (?)",
			lang, keys).Scan(&n).Error; err != nil {
			t.Fatalf("查 %s 词条失败: %v", lang, err)
		}
		if n != int64(len(keys)) {
			t.Errorf("%s 词条 %d 条，期望 %d 条（缺的那条在页面上会显示裸 key 或回落另一种语言）",
				lang, n, len(keys))
		}
	}
}
