package emptystate

import (
	"fmt"
	json "go_wp/pkg/jsonx"
	"strings"

	"go_wp/pkg/builder/core"
)

type View struct {
	Title      string
	IconSVG    string
	HasIcon    bool
	ActionText string
	ActionURL  string
	HasAction  bool
}

func CompileCSS(id string, p *Props, b *core.CSSBuckets) { compileCSS(id, p, b) }

func BuildView(p *Props) View {
	svg, ok := core.IconSVG(strings.TrimSpace(p.Icon))
	url := strings.TrimSpace(p.ActionURL)
	text := strings.TrimSpace(p.ActionText)
	return View{
		Title: strings.TrimSpace(p.Title), IconSVG: svg, HasIcon: ok,
		ActionText: text, ActionURL: url, HasAction: text != "" && url != "",
	}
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
	return &core.NodeView{Type: Type, Template: "emptystate", NodeID: node.ID,
		Classes: strings.Join(classes, " "), TopLevel: topLevel, Props: p, V: view}, nil
}
