package editor_test

import (
	"context"
	"strings"
	"testing"

	"go_wp/pkg/builder/editor"
	json "go_wp/pkg/jsonx"
)

// 短枚举平铺成一行单选：这批断言钉的是「能手点就不用先点开下拉」，
// 以及它与下拉之间的边界 —— 放不下一行时必须退回下拉，补「默认」项时不能超预算。

// segmentField 构造一个只含 select 字段的节点，返回渲染后的该字段。
func segmentField(t *testing.T, options, defaultValue, current string) editor.InspectorField {
	t.Helper()
	schema := `[{"key":"mode","kind":"select","label":"模式","section":"content","options":[` + options + `]}]`
	props := "{}"
	if current != "" {
		props = `{"mode":"` + current + `"}`
	}
	if defaultValue != "" {
		schema = `[{"key":"mode","kind":"select","label":"模式","section":"content","default":"` +
			defaultValue + `","options":[` + options + `]}]`
	}
	doc := &editor.DocNode{ID: "n1", Type: "core.text", Props: json.RawMessage(props)}
	sections, err := editor.BuildInspectorSections(context.Background(), editor.InspectorInput{
		Node:    doc,
		Schemas: map[string]json.RawMessage{"core.text": json.RawMessage(schema)},
	})
	if err != nil {
		t.Fatalf("构建检查器失败: %v", err)
	}
	for _, s := range sections {
		for _, f := range s.Fields {
			if f.Key == "mode" {
				return f
			}
		}
	}
	t.Fatalf("字段 mode 未出现在任何分组里: %+v", sections)
	return editor.InspectorField{}
}

func TestShortSelectRendersAsSegment(t *testing.T) {
	cases := []struct {
		name    string
		options string
		want    string
	}{
		{"两项短标签", `{"value":"a","label":"甲"},{"value":"b","label":"乙"}`, "segment"},
		{"四项短标签", `{"value":"a","label":"甲"},{"value":"b","label":"乙"},{"value":"c","label":"丙"},{"value":"d","label":"丁"}`, "segment"},
		{"五项已含默认项", `{"value":"","label":"默认"},{"value":"a","label":"甲"},{"value":"b","label":"乙"},{"value":"c","label":"丙"},{"value":"d","label":"丁"}`, "segment"},
		{"很多项", `{"value":"a","label":"甲"},{"value":"b","label":"乙"},{"value":"c","label":"丙"},{"value":"d","label":"丁"},{"value":"e","label":"戊"},{"value":"f","label":"己"}`, "select"},
		{"长标签", `{"value":"a","label":"铺满视口（整页分页）"},{"value":"b","label":"页面内滚动区"}`, "select"},
		{"同名标签", `{"value":"a","label":"居中"},{"value":"b","label":"居中"}`, "select"},
		{"单选项", `{"value":"a","label":"唯一"}`, "select"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			f := segmentField(t, tc.options, "", "")
			if f.UI != tc.want {
				t.Fatalf("UI = %q，预期 %q", f.UI, tc.want)
			}
		})
	}
}

// 选项里没有空值项时补「（默认）」，且这一项必须算进行宽预算：
// 5 个真选项 + 默认项 = 6 个按钮，一定会换行，应退回下拉。
func TestSegmentDefaultChipCountsTowardBudget(t *testing.T) {
	five := `{"value":"a","label":"甲"},{"value":"b","label":"乙"},{"value":"c","label":"丙"},{"value":"d","label":"丁"},{"value":"e","label":"戊"}`
	if f := segmentField(t, five, "", ""); f.UI != "select" {
		t.Fatalf("5 项 + 默认项应退回下拉，实际 %q", f.UI)
	}
	four := `{"value":"a","label":"甲"},{"value":"b","label":"乙"},{"value":"c","label":"丙"},{"value":"d","label":"丁"}`
	f := segmentField(t, four, "", "")
	if f.UI != "segment" || !f.SegmentDefault {
		t.Fatalf("4 项无空值项应分段并补默认项，实际 UI=%q SegmentDefault=%v", f.UI, f.SegmentDefault)
	}
	// 自带空值项时不再补，行为保持 5 个按钮。
	withEmpty := `{"value":"","label":"（默认）"},{"value":"a","label":"甲"},{"value":"b","label":"乙"},{"value":"c","label":"丙"},{"value":"d","label":"丁"}`
	if f := segmentField(t, withEmpty, "", ""); f.UI != "segment" || f.SegmentDefault {
		t.Fatalf("自带空值项时不应再补默认项，实际 UI=%q SegmentDefault=%v", f.UI, f.SegmentDefault)
	}
}

// 模板必须让分段字段仍能被提交：值载体带 data-wb-path，按钮带 data-wb-seg-value。
func TestInspectorTemplateRendersSegmentCarrier(t *testing.T) {
	f := editor.InspectorField{Key: "mode", UI: "segment", Label: "模式", Value: "h", SegmentDefault: true, Options: []editor.InspectorOption{
		{Value: "h", Label: "标题&内容", Kind: "header", Selected: true},
		{Value: "f", Label: "匿名", Kind: "footer_mobile"},
		{Value: "other", Label: "其它"},
	}}
	plain := f
	plain.Key, plain.UI = "plain", "select"
	out := renderInspectorFragment(t, "n1", []editor.InspectorSection{{Key: "content", Fields: []editor.InspectorField{f, plain}}})
	for _, want := range []string{
		`data-wb-path="mode" data-wb-kind="select"`,
		`data-wb-path="plain" data-wb-kind="select"`,
		`data-wb-native hidden`,
		`data-wb-seg-value=""`,
		`aria-checked="true" data-wb-seg-value="h">标题&amp;内容</button>`,
		`<option value="h" selected>页眉 · 标题&amp;内容</option>`,
		`<option value="h" selected>标题&amp;内容</option>`,
		`<option value="f">页脚（移动端） · 匿名</option>`,
		`<option value="other">其它</option>`,
	} {
		if !strings.Contains(out, want) {
			t.Errorf("检查器缺少 %q，实际为 %s", want, out)
		}
	}
}

func TestInspectorSelectUsesFieldSemantics(t *testing.T) {
	schema := `[{"key":"advanced.fontFamily","kind":"select","options":[{"value":"serif","label":"宋体"},{"value":"sans","label":"黑体"}]},{"key":"advanced.border.style","kind":"select","options":[{"value":"solid","label":"实线"},{"value":"dashed","label":"虚线"}]}]`
	sections, err := editor.BuildInspectorSections(context.Background(), editor.InspectorInput{
		Node:    &editor.DocNode{ID: "button", Type: "core.button", Props: json.RawMessage("{}")},
		Schemas: map[string]json.RawMessage{"core.button": json.RawMessage(schema)},
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(sections) != 1 || len(sections[0].Fields) != 2 || sections[0].Fields[0].UI != "select" || sections[0].Fields[1].UI != "segment" {
		t.Fatalf("字体保留下拉，边框样式平铺供直接比较，实际 %+v", sections)
	}
}

// 预选生效项只影响 option 与分段按钮，未配置的字段仍可区分，不能污染已修改筛选。
func TestInspectorEffectiveSelectDefaults(t *testing.T) {
	const short = `{"value":"a","label":"甲"},{"value":"b","label":"乙"}`
	const long = short + `,{"value":"c","label":"需要完整展示并且不能在狭窄的属性面板中平铺的长选项"}`
	for _, tc := range []struct {
		name, options, current, ui, selected string
	}{
		{"分段未填", short, "", "segment", "b"},
		{"下拉未填", long, "", "select", "b"},
		{"分段覆盖", short, "a", "segment", "a"},
		{"下拉覆盖", long, "a", "select", "a"},
		{"有意义的空值", `{"value":"","label":"未选择"},` + long, "", "select", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := segmentField(t, tc.options, "b", tc.current)
			if f.UI != tc.ui || f.Value != tc.current || f.SegmentDefault {
				t.Fatalf("原始值或预选语义错误 %+v", f)
			}
			html := renderInspectorFragment(t, "one", []editor.InspectorSection{{Key: "content", Fields: []editor.InspectorField{f}}})
			if strings.Contains(html, "（默认）") || !strings.Contains(html, `<option value="`+tc.selected+`" selected>`) || strings.Count(html, " selected>") != 1 {
				t.Fatalf("应只选中 %q 的实际选项 %s", tc.selected, html)
			}
			if tc.ui == "segment" && !strings.Contains(html, `aria-checked="true" data-wb-seg-value="`+tc.selected+`"`) {
				t.Fatal("分段按钮和下拉选项未同步")
			}
		})
	}
}

func TestCardSkinPickerUsesOneSelect(t *testing.T) {
	field := editor.InspectorField{Key: "cardSkin", UI: "select", Label: "卡片皮肤", Value: "inset"}
	for _, option := range []string{"", "bordered", "minimal", "compact", "split", "centered", "overlay", "inset", "bar", "journal", "rail", "reveal"} {
		field.Options = append(field.Options, editor.InspectorOption{Value: option, Label: "样式" + option, Selected: option == field.Value})
	}
	out := renderInspectorFragment(t, "card", []editor.InspectorSection{{Key: "style", Fields: []editor.InspectorField{field}}})
	if strings.Count(out, `data-wb-path="cardSkin"`) != 1 || !strings.Contains(out, `data-wb-native hidden`) || !strings.Contains(out, `class="wb-seg wb-card-skins"`) || strings.Count(out, `class="wb-card-sample"`) != len(field.Options) || !strings.Contains(out, `aria-checked="true" data-wb-seg-value="inset"`) {
		t.Fatal(out)
	}
	for _, o := range field.Options {
		if !strings.Contains(out, `data-wb-seg-value="`+o.Value+`"`) {
			t.Errorf("缺少卡片样式 %q", o.Value)
		}
	}
}
