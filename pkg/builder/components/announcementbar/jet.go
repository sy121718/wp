package announcementbar

import (
	"fmt"
	"strings"

	json "go_wp/pkg/jsonx"

	"go_wp/pkg/builder/core"
)

type View struct {
	Text        string
	Marquee     bool
	LinkURL     string
	LinkText    string
	HasLink     bool
	Dismissible bool
}

func CompileCSS(id string, p *Props, b *core.CSSBuckets) { compileCSS(id, p, b) }

func BuildView(p *Props) View {
	return buildViewWithLink(p, nil)
}

func buildViewWithLink(p *Props, siteLink func(string) string) View {
	linkURL := strings.TrimSpace(p.LinkURL)
	if linkURL != "" {
		linkURL = core.SiteLinkOrSame(siteLink, linkURL)
	}
	return View{
		Text:        strings.TrimSpace(p.Text),
		Marquee:     p.Marquee,
		LinkURL:     linkURL,
		LinkText:    strings.TrimSpace(p.LinkText),
		HasLink:     linkURL != "",
		Dismissible: p.Dismissible,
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
	view := buildViewWithLink(&p, ctx.ResolveSiteLink)
	core.DeclareViewFeatures(&view, ctx)
	return &core.NodeView{Type: Type, Template: "announcementbar", NodeID: node.ID,
		Classes: strings.Join(classes, " "), TopLevel: topLevel, Props: p, V: view}, nil
}
