package projecthttp

import (
	"testing"

	"go_wp/public/lang"
)

// 词条真源在 public/lang：key 没进词库时，页面上会直接显示这个裸 key。
func TestProjectWriteTextKeysAreRegisteredInLang(t *testing.T) {
	seed, err := lang.Load()
	if err != nil {
		t.Fatalf("装载词条失败: %v", err)
	}
	for _, key := range projectWriteTextKeys {
		if _, ok := seed.Lookup(lang.LangZhCN, key); !ok {
			t.Errorf("文案 key %q 没有出现在 public/lang/zh-CN 里 —— 页面会直接显示这个裸 key", key)
		}
	}
}
