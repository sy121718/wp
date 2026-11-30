package multicard

import (
	"fmt"
	json "go_wp/pkg/jsonx"
	"strings"

	"go_wp/pkg/builder/core"
)

type CardView struct {
	Label   string
	Desc    string
	Value   string
	Checked bool
	Name    string
}

type View struct {
	Cards    []CardView
	Layout   string
	PageSize int
	IsPaged  bool
}

func CompileCSS(id string, p *Props, b *core.CSSBuckets) { compileCSS(id, p, b) }

func BuildView(p *Props) View {
	name := strings.TrimSpace(p.Name)
	cards := make([]CardView, 0, len(p.Cards))
	for _, cd := range p.Cards {
		label := strings.TrimSpace(cd.Label)
		val := strings.TrimSpace(cd.Value)
		if val == "" {
			val = label
		}
		cards = append(cards, CardView{
			Label: label, Desc: strings.TrimSpace(cd.Desc),
			Value: val, Checked: cd.Checked, Name: name,
		})
	}
	layout := layoutOf(p)
	return View{Cards: cards, Layout: layout, PageSize: pageSizeOf(p), IsPaged: layout == LayoutPaged}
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
	return &core.NodeView{Type: Type, Template: "multicard", NodeID: node.ID,
		Classes: strings.Join(classes, " "), TopLevel: topLevel, Props: p, V: view}, nil
}
