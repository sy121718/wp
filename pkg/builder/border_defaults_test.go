package builder

import (
	"testing"

	"go_wp/pkg/builder/core"
	json "go_wp/pkg/jsonx"
)

// borderDefaultsAllowed 记录「默认就带边框」的组件与理由。
//
// 用户要求：全局的边框属性除了表格这类确需例外，一律默认无 —— 组件的验收口径是
// 「拖进画布时没有任何一圈线是用户没设过的」。画布选中态的轮廓是编辑器自己的事，
// 由 internal/module/workbench/inbound/http/scripts/editor_bridge.ts 保证画在元素外侧；
// 这里守的是另一半：组件默认值里不许夹带边框。
var borderDefaultsAllowed = map[string]string{
	"core.table": "bordered 默认开是表格身份：单元格网格线就是表格的形态，用户点名的例外",
}

// TestComponentDefaultsCarryNoBorder 守「组件默认无边框」。
//
// 检查两处来源：
//  1. advanced.border（检查器里的「边框」组）：任何一项非空都会给节点编译出 border，
//     用户拖动滑块到 0 时看到的那圈线曾经被误认成它；
//  2. 组件自带的边框开关（bordered）：默认 true 等于默认有边，必须逐个登记理由。
//
// CSS 里的组件身份边框（卡片/手风琴/表单控件/表格）不在本判据内：它们是组件的长相，
// 与检查器里的边框属性是两件事，逐条记在边框体系审计表里。
func TestComponentDefaultsCarryNoBorder(t *testing.T) {
	checked := 0
	for _, typ := range core.Types() {
		c, err := core.Lookup(typ)
		if err != nil {
			t.Fatalf("core.Types() 给出 %s 但 Lookup 取不到: %v", typ, err)
		}
		pp, ok := c.(core.PaletteProvider)
		if !ok {
			continue
		}
		meta := pp.Palette()
		if len(meta.DefaultProps) == 0 {
			continue
		}
		checked++

		raw, err := json.Marshal(meta.DefaultProps)
		if err != nil {
			t.Errorf("%s 的 DefaultProps 序列化失败: %v", typ, err)
			continue
		}
		var props map[string]any
		if err := json.Unmarshal(raw, &props); err != nil {
			t.Errorf("%s 的 DefaultProps 反序列化失败: %v", typ, err)
			continue
		}

		if adv, ok := props["advanced"].(map[string]any); ok {
			if border, ok := adv["border"].(map[string]any); ok {
				for _, key := range []string{"width", "style", "color", "gradient"} {
					if v, _ := border[key].(string); v != "" {
						t.Errorf("%s 的默认 Props 预置了 advanced.border.%s=%q：拖进画布就有一圈用户没设过的线", typ, key, v)
					}
				}
			}
		}

		if on, ok := props["bordered"].(bool); ok && on {
			if _, allowed := borderDefaultsAllowed[typ]; !allowed {
				t.Errorf("%s 默认 bordered=true：默认边框必须写进 borderDefaultsAllowed 并说明理由", typ)
			}
		}
	}

	if checked < 20 {
		t.Fatalf("只审到 %d 个组件的默认值：注册表没装载全，判据空转", checked)
	}

	// 白名单里留着已删组件就是僵尸条目，会掩盖后来新加的默认边框。
	for typ, why := range borderDefaultsAllowed {
		if _, err := core.Lookup(typ); err != nil {
			t.Errorf("borderDefaultsAllowed 里的 %s 已不在注册表中（%s）：删除过期条目", typ, why)
		}
	}
}
