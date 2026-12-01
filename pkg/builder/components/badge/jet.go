package badge

import (
	"strconv"
	"strings"

	"go_wp/pkg/builder/core"
)

func CompileCSS(id string, p *Props, b *core.CSSBuckets) {
	compileCSS(id, p, b)
}

type View struct {
	Text      string
	AriaLabel string
	Dot       bool
	IconSVG   string
	Href      string
}

func BuildView(p *Props) View {
	return buildViewWithLink(p, nil)
}

func buildViewWithLink(p *Props, siteLink func(string) string) View {
	txt := p.Text
	if p.Count > 0 {
		max := p.MaxCount
		if max <= 0 {
			max = 99
		}
		num := strconv.Itoa(p.Count)
		if p.Count > max {
			num = strconv.Itoa(max) + "+"
		}
		if txt != "" {
			txt = txt + " " + num
		} else {
			txt = num
		}
	}
	aria := txt
	if aria == "" && p.Dot {
		aria = "status"
	}
	iconSVG := ""
	if p.Icon != "" {
		if svg, ok := core.IconSVG(p.Icon); ok {
			iconSVG = svg
		}
	}
	href := ""
	if l := strings.TrimSpace(p.Link); l != "" {
		href = core.SiteLinkOrSame(siteLink, l)
	}
	return View{
		Text:      txt,
		AriaLabel: aria,
		Dot:       p.Dot,
		IconSVG:   iconSVG,
		Href:      href,
	}
}

func nodeViewOf(node *core.Node, topLevel bool, ctx *core.RenderContext) (*core.NodeView, error) {
	return core.AtomViewOf(node, topLevel, ctx, Type, "badge", CompileCSS, func(p *Props) View {
		var linkFn func(string) string
		if ctx != nil {
			linkFn = ctx.ResolveSiteLink
		}
		return buildViewWithLink(p, linkFn)
	})
}
