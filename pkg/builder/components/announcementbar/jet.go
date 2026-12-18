package announcementbar

import (
	"fmt"
	"strings"

	"go_wp/pkg/builder/core"
)

type View struct {
	Text        string
	Marquee     bool
	LinkURL     string
	LinkText    string
	HasLink     bool
	CouponCode  string
	CouponHint  string
	HasCoupon   bool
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
	couponCode := strings.TrimSpace(p.CouponCode)
	couponHint := strings.TrimSpace(p.CouponHint)
	if couponHint == "" {
		couponHint = "揭开领码"
	}
	return View{
		Text:        strings.TrimSpace(p.Text),
		Marquee:     p.Marquee,
		LinkURL:     linkURL,
		LinkText:    strings.TrimSpace(p.LinkText),
		HasLink:     linkURL != "",
		CouponCode:  couponCode,
		CouponHint:  couponHint,
		HasCoupon:   couponCode != "",
		Dismissible: p.Dismissible,
	}
}

func nodeViewOf(node *core.Node, topLevel bool, ctx *core.RenderContext) (*core.NodeView, error) {
	p, err := core.DecodeProps[Props](node.Props)
	if err != nil {
		return nil, fmt.Errorf("节点 %s props 反序列化失败: %w", node.ID, err)
	}
	classes := core.AdvancedClasses(node, &p, ctx, CompileCSS)
	view := buildViewWithLink(&p, ctx.ResolveSiteLink)
	core.DeclareViewFeatures(&view, ctx)
	return &core.NodeView{Type: Type, Template: "announcementbar", NodeID: node.ID,
		Classes: strings.Join(classes, " "), TopLevel: topLevel, Props: p, V: view}, nil
}
