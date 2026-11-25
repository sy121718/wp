package accordion

import (
	"fmt"
	"go_wp/pkg/builder/core"
	json "go_wp/pkg/jsonx"
	"strings"
)

func CompileCSS(id string, p *Props, b *core.CSSBuckets) {
	compileCSS(id, p, b)
}

type ItemView struct {
	Title string

	Open bool
}

type View struct {
	Items []ItemView

	OneOpen bool

	Borderless bool

	ChevronIcon string
}

func BuildView(p *Props) View {
	items := make([]ItemView, 0, len(p.Items))

	opened := false
	for _, it := range p.Items {
		open := it.Open
		if p.OneOpen && open {
			if opened {
				open = false
			}
			opened = true
		}
		items = append(items, ItemView{Title: it.Title, Open: open})
	}
	view := View{Items: items, OneOpen: p.OneOpen, Borderless: p.Borderless}
	if svg, ok := core.IconSVGClass("chevron-down", "sky-accordion-chevron"); ok {
		view.ChevronIcon = svg
	}
	return view
}

func nodeViewOf(node *core.Node, topLevel bool, ctx *core.RenderContext) (*core.NodeView, error) {
	var p Props
	if len(node.Props) > 0 {
		if err := json.Unmarshal(node.Props, &p); err != nil {
			return nil, fmt.Errorf("节点 %s props 反序列化失败: %w", node.ID, err)
		}
	}

	children, err := ctx.BuildChildren(node.Children)
	if err != nil {
		return nil, err
	}

	classes, customID := core.AdvancedClasses(node, &p, ctx)
	CompileCSS(node.ID, &p, ctx.CSS)
	view := BuildView(&p)

	return &core.NodeView{
		Type:     Type,
		Template: "accordion",
		NodeID:   node.ID,
		Classes:  strings.Join(classes, " "),
		CustomID: customID,
		TopLevel: topLevel,
		Props:    p,
		Children: children,
		V:        view,
	}, nil
}
