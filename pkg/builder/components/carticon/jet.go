package carticon

import (
	"fmt"
	"strings"

	"go_wp/pkg/builder/core"
	"go_wp/pkg/builder/optional"
)

type View struct {
	ShowRecentlyViewed   bool
	RecentVariants       []string
	ShowShippingProgress bool
	ShowWishlist         bool
	ShowCompare          bool

	Lang              string
	ProjectID         string
	CheckoutAction    core.ResolvedAction
	HasCheckoutAction bool
	Inline            bool
	Summary           bool
	ShowPanelHead     bool
	DisableAutoOpen   bool

	Mode string

	IconSVG string

	Label string

	Unavailable bool

	ShowLabel bool

	ShowCount bool

	UseDetails bool
}

func CompileCSS(id string, p *Props, b *core.CSSBuckets) {
	compileCSS(id, p, b)
}

func BuildView(p *Props, projectID, lang string) View {
	mode := effectiveMode(p)
	view := View{
		Mode:      mode,
		ProjectID: strings.TrimSpace(projectID), Lang: strings.TrimSpace(lang),
		IconSVG:         iconSVG(p),
		Label:           effectiveLabel(p),
		ShowLabel:       p.ShowLabel,
		ShowCount:       p.ShowCount,
		UseDetails:      mode != ModeHover && mode != ModeInline && mode != ModeSummary,
		Inline:          mode == ModeInline || mode == ModeSummary,
		Summary:         mode == ModeSummary,
		ShowPanelHead:   mode == ModeDrawer || mode == ModeModal,
		DisableAutoOpen: p.DisableAutoOpen,
	}
	if strings.TrimSpace(projectID) == "" {
		view.Unavailable = true
		return view
	}
	return view
}

func (v *View) ResolveActions(node *core.Node, ctx *core.RenderContext) error {
	if _, ok := node.Actions["checkout"]; !ok {
		return nil
	}
	action, err := ctx.ResolveAction(node, "checkout")
	if err != nil {
		return err
	}
	v.CheckoutAction, v.HasCheckoutAction = action, true
	return nil
}

func (v View) DeclareFeatures() (attrs, classes []string) {
	attrs = append(attrs, "data-cart-icon", "data-component-instance")
	if v.Unavailable {
		return attrs, classes
	}
	attrs = append(attrs, "data-read-target", "data-site-read", "data-site-cart", "data-component-part")
	if !v.Summary {
		attrs = append(attrs, "data-write-host", "data-write-status")
	}
	if v.ShowRecentlyViewed {
		attrs = append(attrs, "data-recent-form", "data-write", "data-write-sync", "data-write-session", "data-write-target", "data-write-swap", "data-write-result", "data-write-status")
		classes = append(classes, "btn", "btn-ghost", "btn-sm")
	}
	if v.ShowWishlist || v.ShowCompare {
		attrs = append(attrs, "data-saved-panel")
		classes = append(classes, "btn", "btn-ghost", "btn-sm")
	}
	if !v.Summary && v.HasCheckoutAction {
		classes = append(classes, "btn", "btn-primary")
		if v.CheckoutAction.URL == "" {
			attrs = append(attrs, "data-component-action")
		}
	}
	if v.UseDetails {
		if v.ShowPanelHead {
			classes = append(classes, "btn", "btn-ghost", "btn-icon")
		}
		attrs = append(attrs, "data-cart-icon-panel")
		if v.ShowCount {
			attrs = append(attrs, "data-cart-icon-count")
		}
	}
	return attrs, classes
}

func nodeViewOf(node *core.Node, topLevel bool, ctx *core.RenderContext) (*core.NodeView, error) {
	p, err := core.DecodeProps[Props](node.Props)
	if err != nil {
		return nil, fmt.Errorf("节点 %s props 反序列化失败: %w", node.ID, err)
	}
	allowed := optional.Of(ctx)
	p.ShowShippingProgress = p.ShowShippingProgress && allowed.ShippingProgress
	p.ShowRecentlyViewed = p.ShowRecentlyViewed && allowed.RecentlyViewed
	p.ShowWishlist = p.ShowWishlist && allowed.Wishlist
	p.ShowCompare = p.ShowCompare && allowed.Compare
	if effectiveMode(&p) == ModeSummary {
		p.ShowRecentlyViewed = false
		p.ShowWishlist, p.ShowCompare = false, false
	}
	classes := core.AdvancedClasses(node, &p, ctx, CompileCSS)
	view := BuildView(&p, ctx.ProjectID, ctx.Lang)
	if err := view.ResolveActions(node, ctx); err != nil {
		return nil, fmt.Errorf("节点 %s: %w", node.ID, err)
	}
	view.ShowShippingProgress = p.ShowShippingProgress
	view.ShowRecentlyViewed = p.ShowRecentlyViewed

	view.ShowWishlist = p.ShowWishlist
	view.ShowCompare = p.ShowCompare
	core.DeclareViewFeatures(&view, ctx)
	return &core.NodeView{
		Type:     Type,
		Template: "cart_icon",
		NodeID:   node.ID,
		Classes:  strings.Join(classes, " "),
		TopLevel: topLevel,
		Props:    p,
		V:        view,
	}, nil
}
