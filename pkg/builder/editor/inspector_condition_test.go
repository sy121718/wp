package editor_test

import (
	"context"
	"strings"
	"testing"

	"go_wp/pkg/builder/editor"
	json "go_wp/pkg/jsonx"
)

// 条件显示：字段始终渲染进 DOM（前端要就地翻转 hidden），初始显隐由服务端按生效值算。
// 生效值 = props 里有的用 props，没有的回落到 schema 的 default —— 作者没碰过的字段
// 在 props 里没有这个键，只看 props 会让新建节点永远看不到条件字段。

func conditionalFields(t *testing.T, schema, props string) map[string]editor.InspectorField {
	t.Helper()
	doc := &editor.DocNode{ID: "n1", Type: "core.image", Props: json.RawMessage(props)}
	sections, err := editor.BuildInspectorSections(context.Background(), editor.InspectorInput{
		Node:    doc,
		Schemas: map[string]json.RawMessage{"core.image": json.RawMessage(schema)},
	})
	if err != nil {
		t.Fatalf("构建检查器失败: %v", err)
	}
	out := map[string]editor.InspectorField{}
	for _, s := range sections {
		for _, f := range s.Fields {
			out[f.Key] = f
		}
	}
	return out
}

const conditionalSchema = `[
 {"key":"clickAction","kind":"select","label":"点击动作","section":"content","default":"none","options":[{"value":"none","label":"无"},{"value":"link","label":"打开链接"}]},
 {"key":"link","kind":"url","label":"链接地址","section":"content","showIf":[{"key":"clickAction","values":["link"]}]}
]`

func TestGeometryResponsiveCondition(t *testing.T) {
	schema := `[{"key":"advanced.position","kind":"rselect"},{"key":"advanced.offsetX","kind":"rsize","showIf":[{"key":"advanced.position","values":["absolute","relative","fixed"]}]}]`
	for _, tc := range []struct {
		device string
		hidden bool
	}{{"desktop", false}, {"tablet", true}, {"mobile", true}} {
		sections, err := editor.BuildInspectorSections(context.Background(), editor.InspectorInput{Device: tc.device, Node: &editor.DocNode{ID: "n", Type: "core.heading", Props: json.RawMessage(`{"advanced":{"position":{"desktop":"absolute","tablet":"static"}}}`)}, Schemas: map[string]json.RawMessage{"core.heading": json.RawMessage(schema)}})
		if err != nil {
			t.Fatal(err)
		}
		found := false
		for _, s := range sections {
			for _, f := range s.Fields {
				if f.Key == "advanced.offsetX" {
					found = true
					if f.CondHidden != tc.hidden {
						t.Fatalf("%s hidden=%v", tc.device, f.CondHidden)
					}
				}
			}
		}
		if !found {
			t.Fatal("缺少偏移字段")
		}
	}
}
func TestConditionalFieldHiddenByDefault(t *testing.T) {
	fields := conditionalFields(t, conditionalSchema, `{}`)
	link, ok := fields["link"]
	if !ok {
		t.Fatalf("条件字段必须仍然渲染（前端才有载体可翻转）: %+v", fields)
	}
	if link.ShowIf != "clickAction:link" {
		t.Errorf("ShowIf 表达式 = %q，期望 clickAction:link", link.ShowIf)
	}
	// props 里没有 clickAction，回落 default=none → 隐藏。
	if !link.CondHidden {
		t.Error("clickAction 未设置（默认 none）时链接字段应隐藏")
	}
}

func TestConditionalFieldShownWhenMatched(t *testing.T) {
	fields := conditionalFields(t, conditionalSchema, `{"clickAction":"link"}`)
	if fields["link"].CondHidden {
		t.Error("clickAction=link 时链接字段应显示")
	}
	// 判据字段自身不受条件影响。
	if ctl, ok := fields["clickAction"]; !ok || ctl.CondHidden {
		t.Errorf("判据字段应始终显示: %+v", ctl)
	}
}

// default 声明命中条件时也要显示：生效值走 default 回落，不是只看 props。
func TestConditionalFieldUsesSchemaDefault(t *testing.T) {
	schema := strings.Replace(conditionalSchema, `"default":"none"`, `"default":"link"`, 1)
	fields := conditionalFields(t, schema, `{}`)
	if fields["link"].CondHidden {
		t.Error("default=link 时链接字段应显示")
	}
}

// 模板必须带条件包裹层与 ratio 控件结构：包裹层常驻、显隐只翻 hidden。
func TestInspectorTemplateRendersConditionAndRatio(t *testing.T) {
	raw, err := editor.TemplateFile("fragments/inspector_panel.html")
	if err != nil {
		t.Fatalf("读取检查器模板失败: %v", err)
	}
	tpl := string(raw)
	for _, want := range []string{
		"data-wb-showif=" + "\"" + "{{f.ShowIf}}" + "\"",
		"{{if f.CondHidden}} hidden{{end}}",
		"f.UI == " + "\"" + "ratio" + "\"",
		"data-wb-kind=" + "\"" + "ratio" + "\"",
		"data-wb-ratio-part=" + "\"" + "{{in.Part}}" + "\"",
	} {
		if !strings.Contains(tpl, want) {
			t.Errorf("检查器模板缺少 %q", want)
		}
	}
}
