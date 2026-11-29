package dockmenu

import (
	"fmt"
	json "go_wp/pkg/jsonx"
	"strings"

	"go_wp/pkg/builder/core"
)

type ItemView struct {
	Label string
	Icon  string
	// IconSVG 是图标路径内容；HaIcon 为假时用首字兜底，避免空圆点。
	IconSVG string
	HasIcon bool
	URL     string
	// HasURL 为假时渲染成不可点的图标，不留 href=""（点了会跳回当前页丢草稿）。
	HasURL bool
	// External 控制是否带 target=_blank + rel；内链同窗跳转。
	External bool
}

type View struct {
	Items []ItemView
}

func CompileCSS(id string, p *Props, b *core.CSSBuckets) {
	compileCSS(id, p, b)
}

func BuildView(p *Props) View {
	items := make([]ItemView, 0, len(p.Items))
	for _, it := range p.Items {
		url := strings.TrimSpace(it.URL)
		icon := strings.TrimSpace(it.Icon)
		svg, ok := core.IconSVG(icon)
		items = append(items, ItemView{
			Label:    strings.TrimSpace(it.Label),
			Icon:     icon,
			IconSVG:  svg,
			HasIcon:  ok,
			URL:      url,
			HasURL:   url != "",
			External: p.OpenNewTab || strings.HasPrefix(url, "http://") || strings.HasPrefix(url, "https://"),
		})
	}
	return View{Items: items}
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
	return &core.NodeView{
		Type:     Type,
		Template: "dockmenu",
		NodeID:   node.ID,
		Classes:  strings.Join(classes, " "),
		TopLevel: topLevel,
		Props:    p,
		V:        view,
	}, nil
}
