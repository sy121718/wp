package fabmenu

import (
	"fmt"
	json "go_wp/pkg/jsonx"
	"strings"

	"go_wp/pkg/builder/core"
)

type ActionView struct {
	Label   string
	Kind    string
	Href    string
	Blank   bool
	Index   int
	IconSVG string
	HasIcon bool
	Image   string
	IsLink  bool
	IsQR    bool
	IsTop   bool
	IsCall  bool
	IsEmail bool
}

type View struct {
	Actions   []ActionView
	MainLabel string
}

// DeclareFeatures 把增强脚本要读的属性登记进编译期特征表。
func (v View) DeclareFeatures() (attrs, classes []string) {
	return []string{"data-fab-menu"}, nil
}

func CompileCSS(id string, p *Props, b *core.CSSBuckets) { compileCSS(id, p, b) }

func BuildView(p *Props) View {
	actions := make([]ActionView, 0, len(p.Actions))
	for i, a := range p.Actions {
		kind := actionKind(a.Kind)
		svg, ok := core.IconSVG(strings.TrimSpace(a.Icon))
		av := ActionView{
			Label: strings.TrimSpace(a.Label), Kind: kind, Index: i,
			IconSVG: svg, HasIcon: ok,
		}
		switch kind {
		case "call":
			av.IsCall = true
			av.Href = "tel:" + phoneHref(a.Phone)
		case "email":
			av.IsEmail = true
			av.Href = "mailto:" + strings.TrimSpace(a.Email)
		case "qr":
			av.IsQR = true
			av.Image = strings.TrimSpace(a.Image)
		case "top":
			av.IsTop = true
		default:
			u := strings.TrimSpace(a.URL)
			av.IsLink = true
			av.Href = u
			av.Blank = strings.HasPrefix(u, "http://") || strings.HasPrefix(u, "https://")
		}
		actions = append(actions, av)
	}
	ml := strings.TrimSpace(p.MainLabel)
	if ml == "" {
		ml = "快捷入口"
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
	core.DeclareViewFeatures(&view, ctx)
	return &core.NodeView{Type: Type, Template: "fabmenu", NodeID: node.ID,
		Classes: strings.Join(classes, " "), TopLevel: topLevel, Props: p, V: view}, nil
}
