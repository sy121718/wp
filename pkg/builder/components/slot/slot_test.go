package slot_test

import (
	"strings"
	"testing"

	"go_wp/internal/templates"
	"go_wp/pkg/builder"
	"go_wp/pkg/builder/components/globalref"
	"go_wp/pkg/builder/components/slot"
	"go_wp/pkg/builder/core"
	json "go_wp/pkg/jsonx"
)

type slotTestBlocks map[string][]*core.Node

func (m slotTestBlocks) ResolveBlockRoot(id string) ([]*core.Node, error) { return m[id], nil }

func TestSlotValidateNameAndInterface(t *testing.T) {
	c := &slot.Component{}
	cases := []struct {
		name string
		raw  string
		ok   bool
	}{
		{"默认空名", `{}`, true},
		{"具名插槽", `{"name":"title"}`, true},
		{"超长名称", `{"name":"` + strings.Repeat("a", 65) + `"}`, false},
		{"合法接口", `{"name":"__component-interface","interface":{"props":[{"name":"title","type":"text","nodeId":"h1","field":"text"}]}}`, true},
		{"非法接口类型", `{"name":"__component-interface","interface":{"props":[{"name":"title","type":"color","nodeId":"h1","field":"text"}]}}`, false},
		{"接口引用非法节点", `{"name":"__component-interface","interface":{"props":[{"name":"title","type":"text","nodeId":"","field":"text"}]}}`, false},
	}
	for _, tc := range cases {
		err := c.Validate(&core.Node{ID: "s1", Type: slot.Type, Props: json.RawMessage(tc.raw)}, map[string]bool{})
		if tc.ok && err != nil {
			t.Errorf("%s: 应通过校验，实际 %v", tc.name, err)
		}
		if !tc.ok && err == nil {
			t.Errorf("%s: 应拒绝，实际通过", tc.name)
		}
	}
}

func TestSlotRendersPlaceholderWithDefaultAndNamedName(t *testing.T) {
	build, ok := core.LookupViewBuilder(slot.Type)
	if !ok {
		t.Fatal("core.slot 未注册视图构建函数")
	}
	ctx := &core.RenderContext{CSS: core.NewCSSBuckets(), NodeBudget: core.NewNodeBudget()}
	cases := []struct {
		props string
		want  string
	}{
		{`{}`, "default"},
		{`{"name":"title"}`, "title"},
		{`{"name":"  "}`, "default"},
	}
	for _, tc := range cases {
		node := &core.Node{ID: "slot-1", Type: slot.Type, Props: json.RawMessage(tc.props)}
		view, err := build(node, false, ctx)
		if err != nil {
			t.Fatalf("构建视图失败: %v", err)
		}
		if view == nil || view.Template != "slot" {
			t.Fatalf("视图模板应为 slot，实际 %+v", view)
		}
		v, ok := view.V.(slot.View)
		if !ok || v.Name != tc.want {
			t.Fatalf("props %s 的插槽名 = %v，期望 %q", tc.props, view.V, tc.want)
		}
	}
}

func TestGlobalrefInjectDefaultAndNamedSlotsAndNestedInstances(t *testing.T) {
	inner := []*core.Node{
		{ID: "inner-slot", Type: slot.Type, Props: json.RawMessage(`{"name":"default"}`)},
	}
	outer := []*core.Node{
		{ID: "outer-default", Type: slot.Type, Props: json.RawMessage(`{"name":"default"}`)},
		{ID: "outer-named", Type: slot.Type, Props: json.RawMessage(`{"name":"title"}`)},
		// 块内嵌一个引用，验证嵌套 globalref 展开时槽位子节点仍进入渲染树。
		{ID: "nested-ref", Type: globalref.Type, Props: json.RawMessage(`{"blockId":"inner"}`), Children: []*core.Node{
			{ID: "nested-child", Type: "core.text", Props: json.RawMessage(`{"mode":"plaintext","text":"嵌套块插槽内容"}`)},
		}},
	}
	page := &builder.Page{
		Settings: builder.PageSettings{Layout: builder.PageLayout{Mode: builder.LayoutFull}},
		Root: []*core.Node{
			{
				ID: "ref1", Type: globalref.Type, Props: json.RawMessage(`{"blockId":"outer"}`),
				Children: []*core.Node{
					{ID: "c-default", Type: "core.text", Props: json.RawMessage(`{"mode":"plaintext","text":"页面默认内容"}`)},
					{ID: "c-named", Name: "title", Type: "core.text", Props: json.RawMessage(`{"mode":"plaintext","text":"页面具名内容"}`)},
				},
			},
			{
				// 重复实例：同一块第二个引用实例必须独立展开，互不复用错误内容。
				ID: "ref2", Type: globalref.Type, Props: json.RawMessage(`{"blockId":"inner"}`),
				Children: []*core.Node{
					{ID: "c-second", Type: "core.text", Props: json.RawMessage(`{"mode":"plaintext","text":"重复实例内容"}`)},
				},
			},
		},
	}
	set, err := templates.NewEmbeddedComponentSet()
	if err != nil {
		t.Fatal(err)
	}
	compiled, err := builder.Compile(page,
		builder.WithComponentSet(set),
		builder.WithBlockResolver(slotTestBlocks{"outer": outer, "inner": inner}))
	if err != nil {
		t.Fatalf("Compile 失败: %v", err)
	}
	html := compiled.HTML
	for _, want := range []string{"页面默认内容", "页面具名内容", "嵌套块插槽内容", "重复实例内容"} {
		if !strings.Contains(html, want) {
			t.Errorf("渲染输出缺少 %q:\n%s", want, html)
		}
	}
	if strings.Count(html, "重复实例内容") != 1 {
		t.Errorf("重复实例应只输出一次自己传入的插槽内容:\n%s", html)
	}
	if got := strings.Count(html, "嵌套块插槽内容"); got != 1 {
		t.Errorf("嵌套块默认插槽应注入一次，实际 %d 次:\n%s", got, html)
	}
}
func TestSlotRendersHiddenPlaceholderHTML(t *testing.T) {
	page := &builder.Page{
		Settings: builder.PageSettings{Layout: builder.PageLayout{Mode: builder.LayoutFull}},
		Root:     []*core.Node{{ID: "slot-1", Type: slot.Type, Props: json.RawMessage(`{"name":"title"}`)}},
	}
	set, err := templates.NewEmbeddedComponentSet()
	if err != nil {
		t.Fatal(err)
	}
	compiled, err := builder.Compile(page, builder.WithComponentSet(set))
	if err != nil {
		t.Fatalf("Compile 失败: %v", err)
	}
	if !strings.Contains(compiled.HTML, `data-sky-slot="title"`) || !strings.Contains(compiled.HTML, "hidden") {
		t.Fatalf("插槽占位应输出隐藏占位标记:\n%s", compiled.HTML)
	}
}
