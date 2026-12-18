package tabs

import (
	"fmt"
	"strconv"
	"strings"

	"go_wp/pkg/builder/core"
)

func CompileCSS(id string, p *Props, b *core.CSSBuckets) {
	compileCSS(id, p, b)
}

type TabView struct {
	ID string

	Name string

	Checked bool

	Label string

	IconSVG string
}

type View struct {
	Tabs []TabView

	Vertical bool
}

func (v View) DeclareFeatures() (attrs, classes []string) {
	return []string{"data-wb-seg"}, nil
}

// BuildView 将单次渲染的 DOM 身份用于原生标签关联与单选分组。
func BuildView(instanceID string, p *Props) View {
	tabs := make([]TabView, 0, len(p.Tabs))
	for i, t := range p.Tabs {
		iconSVG := ""
		if t.Icon != "" {
			if svg, ok := core.IconSVG(t.Icon); ok {
				iconSVG = svg
			}
		}
		tabs = append(tabs, TabView{
			ID:      "sky-tabs-" + instanceID + "-" + strconv.Itoa(i),
			Name:    "sky-tabs-" + instanceID,
			Checked: i == 0,
			Label:   t.Label,
			IconSVG: iconSVG,
		})
	}
	return View{Tabs: tabs, Vertical: p.Vertical}
}

func nodeViewOf(node *core.Node, topLevel bool, ctx *core.RenderContext) (*core.NodeView, error) {
	p, err := core.DecodeProps[Props](node.Props)
	if err != nil {
		return nil, fmt.Errorf("节点 %s props 反序列化失败: %w", node.ID, err)
	}

	children, err := ctx.BuildChildren(node.Children)
	if err != nil {
		return nil, err
	}

	classes := core.AdvancedClasses(node, &p, ctx, CompileCSS)
	view := BuildView(ctx.DOMID(node.ID), &p)
	core.DeclareViewFeatures(&view, ctx)

	return &core.NodeView{
		Type:     Type,
		Template: "tabs",
		NodeID:   node.ID,
		Classes:  strings.Join(classes, " "),
		TopLevel: topLevel,
		Props:    p,
		Children: children,
		V:        view,
	}, nil
}
