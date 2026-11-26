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
	raw, err := editor.TemplateFile("fragments/inspector_panel.html")
	if err != nil {
		t.Fatalf("读取检查器模板失败: %v", err)
	}
	tpl := string(raw)
	for _, want := range []string{
		`f.UI == "segment"`,
		`data-wb-seg-value=""`,
		`data-wb-seg-value="{{o.Value}}"`,
		`data-wb-native hidden`,
	} {
		if !strings.Contains(tpl, want) {
			t.Errorf("检查器模板缺少 %q", want)
		}
	}
	// 值载体若没有 data-wb-path，选择就写不回模型。
	if strings.Count(tpl, `data-wb-path="{{f.Key}}" data-wb-kind="select"`) < 2 {
		t.Error("分段与下拉都要输出 data-wb-path 值载体")
	}
}
