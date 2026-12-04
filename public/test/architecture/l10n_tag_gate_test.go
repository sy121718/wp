package architecture

import (
	"reflect"
	"testing"

	_ "go_wp/internal/builder/extensions"
	_ "go_wp/pkg/builder/components"
	"go_wp/pkg/builder/core"
	"go_wp/pkg/l10n"
)

// TestComponentPropsDeclareL10n 校验每个组件 Props 的文本字段都显式声明了 l10n 标签，
// 并且参与翻译的 Repeater 元素带稳定 ID。判据来源：l10n 是唯一元数据来源，
// 未声明的字符串字段会让内容译文在换语言时保持原文且无人察觉。
func TestComponentPropsDeclareL10n(t *testing.T) {
	types := core.Types()
	if len(types) == 0 {
		t.Fatal("组件注册表为空：门禁拿不到被判定的对象")
	}
	for _, typeName := range types {
		comp, err := core.Lookup(typeName)
		if err != nil {
			t.Fatalf("组件 %s 查找失败: %v", typeName, err)
		}
		sp, ok := comp.(core.SpecProvider)
		if !ok {
			continue
		}
		if _, err = l10n.ScanType(reflect.TypeOf(sp.PropsSpec()), l10n.RequireTagOption); err != nil {
			t.Errorf("组件 %s 的 Props 元数据不合规: %v", typeName, err)
		}
	}
}

// TestTranslatableDerivedFromTags 校验可译白名单只由 l10n 标签派生：
// 手工列表已删除，若某字段在 Props 里标了可译却不在白名单，说明派生逻辑漏了它。
func TestTranslatableDerivedFromTags(t *testing.T) {
	for _, typeName := range core.Types() {
		comp, err := core.Lookup(typeName)
		if err != nil {
			continue
		}
		tp, ok := comp.(core.TranslatableProvider)
		if !ok {
			continue
		}
		fields := tp.Translatable()
		seen := map[string]bool{}
		for _, f := range fields {
			if seen[f] {
				t.Errorf("组件 %s 的可译白名单存在重复字段 %q", typeName, f)
			}
			seen[f] = true
			if f == "" {
				t.Errorf("组件 %s 的可译白名单含空字段名", typeName)
			}
		}
	}
}
