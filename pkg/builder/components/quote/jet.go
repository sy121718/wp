package quote

import (
	"go_wp/pkg/richtext"
	"strings"

	"go_wp/pkg/builder/core"
)

func CompileCSS(id string, p *Props, b *core.CSSBuckets) {
	compileCSS(id, p, b)
}

type View struct {
	Text string

	Author string
	Role   string
	Avatar string
	Source string

	Stars []int

	HasAuthor    bool
	HasRole      bool
	HasAvatar    bool
	HasSource    bool
	HasRating    bool
	HasQuoteIcon bool
	RichMeta     bool
}

func BuildView(p *Props, siteLink func(string) string) View {
	source := p.Source
	if strings.TrimSpace(source) != "" {
		source = core.SiteLinkOrSame(siteLink, source)
	}
	role := strings.TrimSpace(p.Role)
	avatar := strings.TrimSpace(p.Avatar)
	var stars []int
	if p.Rating > 0 && p.Rating <= 5 {
		stars = make([]int, p.Rating)
	}
	return View{
		Text:         richtext.RichTextHTML(p.Text),
		Author:       p.Author,
		Role:         role,
		Avatar:       avatar,
		Source:       source,
		Stars:        stars,
		HasAuthor:    p.Author != "",
		HasRole:      role != "",
		HasAvatar:    avatar != "",
		HasSource:    p.Source != "",
		HasRating:    len(stars) > 0,
		HasQuoteIcon: p.ShowQuoteIcon,
		RichMeta:     role != "" || avatar != "",
	}
}

func nodeViewOf(node *core.Node, topLevel bool, ctx *core.RenderContext) (*core.NodeView, error) {
	return core.AtomViewOf(node, topLevel, ctx, Type, "quote", CompileCSS, func(p *Props) View {
		return BuildView(p, ctx.ResolveSiteLink)
	})
}
