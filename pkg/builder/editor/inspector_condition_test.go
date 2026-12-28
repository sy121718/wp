package editor_test

import (
	"bytes"
	"context"
	"strings"
	"testing"

	"go_wp/pkg/builder/core"
	"go_wp/pkg/builder/editor"
	json "go_wp/pkg/jsonx"
	"go_wp/pkg/view/engine"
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
	tpl := inspectorTemplate(t)
	vars := make(engine.VarMap)
	vars.Set("t", func(_, fallback string, _ ...any) string { return fallback })
	for _, hidden := range []bool{true, false} {
		field := editor.InspectorField{Key: "props.ratio", UI: "ratio", Value: "16:9", Label: "比例", ShowIf: "mode:fixed", CondHidden: hidden,
			Inputs: []editor.InspectorSubInput{{Part: "w", Value: "16"}, {Part: "h", Value: "9"}}}
		var buf bytes.Buffer
		if err := tpl.Execute(&buf, vars, map[string]any{"NodeID": "image", "Sections": []editor.InspectorSection{{Key: "style", Open: true, Fields: []editor.InspectorField{field}}}}); err != nil {
			t.Fatal(err)
		}
		cond := `data-wb-showif="mode:fixed"`
		if hidden {
			cond += " hidden"
		}
		for _, want := range []string{cond + ">", `data-wb-kind="ratio" value="16:9"`, `data-wb-ratio-part="w" value="16"`, `data-wb-ratio-part="h" value="9"`} {
			if !strings.Contains(buf.String(), want) {
				t.Errorf("hidden=%t 缺少 %q，实际输出 %s", hidden, want, buf.String())
			}
		}
	}
}

// 嵌套 ct:"group" 内的 showif：同组字段就近加前缀，外层顶层字段自动回退解析。
func TestNestedGroupShowIfResolvesOuterAndSiblingKeys(t *testing.T) {
	type innerCols struct {
		Desktop int `json:"desktop,omitempty" ct:"select,1=1列,2=2列,sec=layout,label=桌面列数,showif=mode:grid"`
	}
	type gridGroup struct {
		Columns innerCols `json:"columns,omitempty" ct:"group"`
		Gap     string    `json:"gap,omitempty" ct:"dimension,sec=layout,label=列间距,showif=mode:grid"`
	}
	type iconGroup struct {
		Source string `json:"source,omitempty" ct:"select,builtin=内置,media=图片,default=builtin,sec=content,label=来源"`
		Name   string `json:"name,omitempty" ct:"string,sec=content,label=图标名,showif=source:builtin"`
	}
	type sampleProps struct {
		Mode string    `json:"mode,omitempty" ct:"select,grid=网格,carousel=轮播,default=grid,sec=content,label=模式"`
		Grid gridGroup `json:"grid,omitempty" ct:"group"`
		Icon iconGroup `json:"icon,omitempty" ct:"group"`
	}

	raw, err := core.SchemaJSON(&sampleProps{})
	if err != nil {
		t.Fatalf("SchemaJSON 解析嵌套 showif 失败: %v", err)
	}
	fieldsGrid := conditionalFields(t, string(raw), `{}`)
	if fieldsGrid["grid.columns.desktop"].ShowIf != "mode:grid" || fieldsGrid["grid.columns.desktop"].CondHidden {
		t.Fatalf("默认 mode=grid 下嵌套列数应引用顶层 mode 且显示: %+v", fieldsGrid["grid.columns.desktop"])
	}
	if fieldsGrid["icon.name"].ShowIf != "icon.source:builtin" || fieldsGrid["icon.name"].CondHidden {
		t.Fatalf("同组相对条件应解析为 icon.source:builtin 且显示: %+v", fieldsGrid["icon.name"])
	}

	fieldsCarousel := conditionalFields(t, string(raw), `{"mode":"carousel","icon":{"source":"media"}}`)
	if !fieldsCarousel["grid.columns.desktop"].CondHidden || !fieldsCarousel["grid.gap"].CondHidden {
		t.Fatalf("mode=carousel 下网格组字段应隐藏: %+v / %+v", fieldsCarousel["grid.columns.desktop"], fieldsCarousel["grid.gap"])
	}
	if !fieldsCarousel["icon.name"].CondHidden {
		t.Fatalf("icon.source=media 下 icon.name 应隐藏: %+v", fieldsCarousel["icon.name"])
	}
}
