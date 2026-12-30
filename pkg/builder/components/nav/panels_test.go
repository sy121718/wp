package nav

import (
	"go_wp/pkg/builder/core"
	json "go_wp/pkg/jsonx"
	"strings"
	"testing"
)

func TestPanelContract(t *testing.T) {
	for _, tc := range []struct {
		name   string
		bad    bool
		change func(*Props, *core.Node)
	}{
		{"自动", false, func(p *Props, n *core.Node) {}},
		{"通栏", false, func(p *Props, n *core.Node) { p.Items[0].PanelWidth = "full" }},
		{"最大", false, func(p *Props, n *core.Node) { p.Items[0].PanelWidth = "4096px" }},
		{"过宽", true, func(p *Props, n *core.Node) { p.Items[0].PanelWidth = "4097px" }},
		{"非像素", true, func(p *Props, n *core.Node) { p.Items[0].PanelWidth = "60vw" }},
		{"注入", true, func(p *Props, n *core.Node) { p.Items[0].PanelWidth = "10px;display:none" }},
		{"绑定", true, func(p *Props, n *core.Node) { p.Navigation = "remote" }},
		{"位置", true, func(p *Props, n *core.Node) { p.Menu = "header" }},
		{"子项", true, func(p *Props, n *core.Node) { p.Items[0].Children = []Item{{Label: "链接"}} }},
		{"子面板", true, func(p *Props, n *core.Node) { p.Items = []Item{{Label: "链接", Children: p.Items}} }},
		{"块", true, func(p *Props, n *core.Node) { p.Items[0].PanelBlockID = "external" }},
		{"无键", true, func(p *Props, n *core.Node) { p.Panels[0].Key = "" }},
		{"非法键", true, func(p *Props, n *core.Node) { p.Panels[0].Key = "1 [] " }},
		{"缺失", true, func(p *Props, n *core.Node) { p.Items[0].PanelKey = "missing" }},
		{"未引用", true, func(p *Props, n *core.Node) { p.Items[0].PanelKey = "" }},
		{"未对齐", true, func(p *Props, n *core.Node) { n.Children = nil }},
		{"空节点", true, func(p *Props, n *core.Node) { n.Children[0] = nil }},
		{"重复键", true, func(p *Props, n *core.Node) {
			p.Panels = append(p.Panels, p.Panels[0])
			n.Children = append(n.Children, n.Children[0])
		}},
		{"多入口", true, func(p *Props, n *core.Node) { p.Items = append(p.Items, p.Items[0]) }},
		{"重复ID", true, func(p *Props, n *core.Node) { n.Children[0].ID = n.ID }},
		{"子节点非法", true, func(p *Props, n *core.Node) { n.Children[0].Props = []byte(`{"items":[{"label":""}]}`) }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p := Props{Items: []Item{{Label: "面板", PanelKey: "show", PanelWidth: "auto"}}, Panels: []Panel{{Key: "show"}}}
			n := &core.Node{ID: "head", Type: Type, Children: []*core.Node{{ID: "child", Type: Type, Props: []byte(`{"items":[{"label":"链接"}]}`)}}}
			tc.change(&p, n)
			raw, err := json.Marshal(p)
			if err != nil {
				t.Fatal(err)
			}
			n.Props = raw
			if err = core.ValidateNode(n, map[string]bool{}); (err != nil) != tc.bad {
				t.Fatalf("校验结果 %v", err)
			}
		})
	}
}

func TestPanelChildBudget(t *testing.T) {
	n := &core.Node{ID: "nav", Type: Type, Props: []byte(`{"items":[{"label":"链接","panelKey":"x"}],"panels":[{"key":"x"}]}`), Children: []*core.Node{{ID: "item", Type: Type}}}
	ctx := &core.RenderContext{CSS: &core.CSSBuckets{}, NodeBudget: core.NewNodeBudget()}
	for i := 0; i < core.MaxExpandedNodes; i++ {
		if err := ctx.NodeBudget.Take(); err != nil {
			t.Fatal(err)
		}
	}
	ctx.SetChildViewBuilder(func(child *core.Node, top bool, c *core.RenderContext) (*core.NodeView, error) {
		if top || child != n.Children[0] || c != ctx {
			t.Fatal("内嵌子树须共享父作用域与预算")
		}
		return nil, c.NodeBudget.Take()
	})
	if _, err := nodeViewOf(n, true, ctx); err == nil || !strings.Contains(err.Error(), "上限") {
		t.Fatalf("未保留子节点失败 %v", err)
	}
}
