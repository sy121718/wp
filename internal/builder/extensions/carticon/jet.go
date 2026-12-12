package carticon

import (
	"fmt"
	json "go_wp/pkg/jsonx"
	"net/url"
	"strings"

	"go_wp/pkg/builder/core"
)

type View struct {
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

	CartViewURL string

	SummaryURL string
}

func CompileCSS(id string, p *Props, b *core.CSSBuckets) {
	compileCSS(id, p, b)
}

func BuildView(p *Props, projectID, lang string) View {
	mode := effectiveMode(p)
	view := View{
		Mode:       mode,
		ProjectID:  strings.TrimSpace(projectID),
		IconSVG:    iconSVG(p),
		Label:      effectiveLabel(p),
		ShowLabel:  p.ShowLabel,
		ShowCount:  p.ShowCount,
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
	q := url.Values{}
	q.Set("projectId", strings.TrimSpace(projectID))

	if l := strings.TrimSpace(lang); l != "" {
		q.Set("lang", l)
	}
	encoded := q.Encode()
	view.CartViewURL = cartViewPath + "?" + encoded
	view.SummaryURL = cartSummaryPath + "?" + encoded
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

		return attrs, nil
	}
	attrs = append(attrs, "data-site-read", "data-site-cart", "data-write", "hx-post", "hx-target", "hx-swap", "hx-sync", "hx-disable", "data-component-part")
	if v.HasCheckoutAction {
		attrs = append(attrs, "data-component-action")
	}
	if v.UseDetails {
		attrs = append(attrs, "data-cart-icon-panel")
		if v.ShowCount {
			attrs = append(attrs, "data-cart-icon-count")
		}
	}
	return attrs, nil
}

func nodeViewOf(node *core.Node, topLevel bool, ctx *core.RenderContext) (*core.NodeView, error) {
	var p Props
	if len(node.Props) > 0 {
		if err := json.Unmarshal(node.Props, &p); err != nil {
			return nil, fmt.Errorf("节点 %s props 反序列化失败: %w", node.ID, err)
		}
	}
	classes := core.AdvancedClasses(node, &p, ctx, CompileCSS)
	view := BuildView(&p, ctx.ProjectID, ctx.Lang)
	if err := view.ResolveActions(node, ctx); err != nil {
		return nil, fmt.Errorf("节点 %s: %w", node.ID, err)
	}
	core.ApplyI18n(&view, ctx)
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
