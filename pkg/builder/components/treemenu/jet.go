package treemenu

import (
	"fmt"
	json "go_wp/pkg/jsonx"
	"strings"

	"go_wp/pkg/builder/core"
)

type ItemView struct {
	Label    string
	Href     string
	Blank    bool
	Active   bool
	HasChild bool
	Children []ItemView
}

type View struct {
	Items []ItemView
	// HasActive 决定是否给顶层容器加高亮路径样式。
	HasActive bool
}

func CompileCSS(id string, p *Props, b *core.CSSBuckets) { compileCSS(id, p, b) }

func buildItems(items []Item, active string) (out []ItemView, anyActive bool) {
	out = make([]ItemView, 0, len(items))
	for _, it := range items {
		u := strings.TrimSpace(it.URL)
		label := strings.TrimSpace(it.Label)
		isActive := active != "" && label == active
		iv := ItemView{
			Label: label, Href: u, Active: isActive,
			Blank:    strings.HasPrefix(u, "http://") || strings.HasPrefix(u, "https://"),
			HasChild: len(it.Children) > 0,
		}
		if iv.HasChild {
			var childActive bool
			iv.Children, childActive = buildItems(it.Children, active)
			if childActive {
				anyActive = true
			}
		}
		if isActive {
			anyActive = true
		}
		out = append(out, iv)
	}
	return out, anyActive
}

func BuildView(p *Props) View {
	items, has := buildItems(p.Items, strings.TrimSpace(p.ActiveText))
	return View{Items: items, HasActive: has}
}

func nodeViewOf(node *core.Node, topLevel bool, ctx *core.RenderContext) (*core.NodeView, error) {
	var p Props
	if len(node.Props) > 0 {
		if err := json.Unmarshal(node.Props, &p); err != nil {
			return nil, fmt.Errorf("节点 %s props 反序列化失败: %w", node.ID, err)
		}
	}
	classes := core.AdvancedClasses(node, &p, ctx, CompileCSS)
	view := BuildView(&p)
	core.ApplyI18n(&view, ctx)
	return &core.NodeView{Type: Type, Template: "treemenu", NodeID: node.ID,
		Classes: strings.Join(classes, " "), TopLevel: topLevel, Props: p, V: view}, nil
}
