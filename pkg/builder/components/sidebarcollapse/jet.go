package sidebarcollapse

import (
	"fmt"
	json "go_wp/pkg/jsonx"
	"strings"

	"go_wp/pkg/builder/core"
)

type ItemView struct {
	Label   string
	IconSVG string
	HasIcon bool
	Href    string
	Active  bool
	Blank   bool
}

type View struct {
	Items       []ItemView
	Title       string
	DefaultOpen bool
	ToggleText  string
}

func CompileCSS(id string, p *Props, b *core.CSSBuckets) { compileCSS(id, p, b) }

func BuildView(p *Props) View {
	items := make([]ItemView, 0, len(p.Items))
	for _, it := range p.Items {
		svg, ok := core.IconSVG(strings.TrimSpace(it.Icon))
		u := strings.TrimSpace(it.URL)
		items = append(items, ItemView{
			Label: strings.TrimSpace(it.Label), IconSVG: svg, HasIcon: ok,
			Href: u, Active: it.Active,
			Blank: strings.HasPrefix(u, "http://") || strings.HasPrefix(u, "https://"),
		})
	}
	title := strings.TrimSpace(p.Title)
	if title == "" {
		title = "菜单"
	}
	return View{Items: items, Title: title, DefaultOpen: p.DefaultOpen, ToggleText: "收起侧栏"}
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
	return &core.NodeView{Type: Type, Template: "sidebarcollapse", NodeID: node.ID,
		Classes: strings.Join(classes, " "), TopLevel: topLevel, Props: p, V: view}, nil
}
