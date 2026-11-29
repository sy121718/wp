package fabmenu

import (
	"fmt"
	json "go_wp/pkg/jsonx"
	"strings"

	"go_wp/pkg/builder/core"
)

type ActionView struct {
	Label   string
	Href    string
	Blank   bool
	Index   int
	IconSVG string
	HasIcon bool
}

type View struct {
	Actions   []ActionView
	MainLabel string
}

func CompileCSS(id string, p *Props, b *core.CSSBuckets) { compileCSS(id, p, b) }

func BuildView(p *Props) View {
	actions := make([]ActionView, 0, len(p.Actions))
	for i, a := range p.Actions {
		u := strings.TrimSpace(a.URL)
		svg, ok := core.IconSVG(strings.TrimSpace(a.Icon))
		actions = append(actions, ActionView{
			Label: strings.TrimSpace(a.Label), Href: u, Index: i,
			Blank:   strings.HasPrefix(u, "http://") || strings.HasPrefix(u, "https://"),
			IconSVG: svg, HasIcon: ok,
		})
	}
	ml := strings.TrimSpace(p.MainLabel)
	if ml == "" {
		ml = "操作"
	}
	return View{Actions: actions, MainLabel: ml}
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
	return &core.NodeView{Type: Type, Template: "fabmenu", NodeID: node.ID,
		Classes: strings.Join(classes, " "), TopLevel: topLevel, Props: p, V: view}, nil
}
