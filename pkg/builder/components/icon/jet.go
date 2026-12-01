package icon

import (
	"strings"

	"go_wp/pkg/builder/core"
)

func CompileCSS(id string, p *Props, b *core.CSSBuckets) {
	compileCSS(id, p, b)
}

type View struct {
	IconSVG  string
	IsLink   bool
	LinkHref string
}

func BuildView(p *Props) View {
	return buildViewWithLink(p, nil)
}

func buildViewWithLink(p *Props, siteLink func(string) string) View {
	name := p.IconName
	if name == "" {
		name = defaultIconName
	}
	path, ok := iconPath(name)
	if !ok {
		path, _ = iconPath(defaultIconName)
	}
	link := strings.TrimSpace(p.Link)
	if link != "" {
		link = core.SiteLinkOrSame(siteLink, link)
	}
	return View{IconSVG: path, IsLink: link != "", LinkHref: link}
}

func nodeViewOf(node *core.Node, topLevel bool, ctx *core.RenderContext) (*core.NodeView, error) {
	return core.AtomViewOf(node, topLevel, ctx, Type, "icon", CompileCSS, func(p *Props) View {
		return buildViewWithLink(p, ctx.ResolveSiteLink)
	})
}
