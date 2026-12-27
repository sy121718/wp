package minicart

import (
	"fmt"
	"strings"

	"go_wp/pkg/builder/core"
)

type View struct {
	Lang      string
	ProjectID string

	Unavailable bool

	IconSVG string

	Label string

	ShowLabel bool

	ShowCount bool

	DisableAutoOpen bool

	DrawerLeft bool

	CheckoutAction    core.ResolvedAction
	HasCheckoutAction bool

	CheckoutHref string
}

func BuildView(p *Props, projectID, lang string) View {
	view := View{
		ProjectID: strings.TrimSpace(projectID), Lang: strings.TrimSpace(lang),
		IconSVG:         iconSVG(p),
		Label:           strings.TrimSpace(p.Label),
		ShowLabel:       p.ShowLabel,
		ShowCount:       p.ShowCount,
		DisableAutoOpen: p.DisableAutoOpen,
		DrawerLeft:      strings.TrimSpace(p.DrawerSide) == "left",
	}
	view.CheckoutHref = strings.TrimSpace(p.CheckoutURL)
	if view.CheckoutHref == "" {
		view.CheckoutHref = "/checkout"
	}
	if view.ProjectID == "" {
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
	attrs = append(attrs, "data-mini-cart", "data-component-instance")
	if v.Unavailable {
		return attrs, nil
	}
	attrs = append(attrs, "data-read-target", "data-site-read", "data-site-cart", "data-write-host", "data-write-status", "data-component-part")
	if v.HasCheckoutAction && v.CheckoutAction.URL == "" {
		attrs = append(attrs, "data-component-action")
	}
	return attrs, []string{"btn", "btn-primary", "btn-ghost", "btn-icon"}
}

func nodeViewOf(node *core.Node, topLevel bool, ctx *core.RenderContext) (*core.NodeView, error) {
	p, err := core.DecodeProps[Props](node.Props)
	if err != nil {
		return nil, fmt.Errorf("节点 %s props 反序列化失败: %w", node.ID, err)
	}
	classes := core.AdvancedClasses(node, &p, ctx, compileCSS)
	view := BuildView(&p, ctx.ProjectID, ctx.Lang)
	if err := view.ResolveActions(node, ctx); err != nil {
		return nil, fmt.Errorf("节点 %s: %w", node.ID, err)
	}
	if view.DrawerLeft {
		classes = append(classes, "is-left")
	}
	core.DeclareViewFeatures(&view, ctx)
	return &core.NodeView{
		Type:     Type,
		Template: "minicart",
		NodeID:   node.ID,
		Classes:  strings.Join(classes, " "),
		TopLevel: topLevel,
		Props:    p,
		V:        view,
	}, nil
}
