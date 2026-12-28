package addtocart

import (
	"fmt"
	"strings"

	"go_wp/internal/builder/commerceport"
	"go_wp/internal/builder/productkit"
	"go_wp/pkg/builder/core"
	"go_wp/pkg/builder/optional"
)

type Row struct{ VariantID, Label string }

type View struct {
	ShowRecentlyViewed   bool
	RecentVariants       []string
	ShowShippingProgress bool
	ShowWishlist         bool
	ShowCompare          bool

	Unavailable bool

	ProductID string
	ProjectID string

	Lang string

	Label string

	ShowQuantity bool

	ShowBuyNow  bool
	BuyNowLabel string
	BuyNowHref  string
	FullWidth   bool

	Rows []Row

	ChooseVariant bool

	// CatalogMode 为真时前台只展示"暂不开放购买"，不渲染购物车表单。
	CatalogMode bool
}

func CompileCSS(id string, p *Props, b *core.CSSBuckets) {
	compileCSS(id, p, b)
}

func BuildView(p *Props, content core.ContentResolver, projectID, lang string) (View, error) {
	projectID, lang = strings.TrimSpace(projectID), strings.TrimSpace(lang)
	view := View{
		ProjectID:    projectID,
		Lang:         lang,
		Label:        effectiveLabel(p),
		ShowQuantity: p.ShowQuantity,
		ShowBuyNow:   p.ShowBuyNow,
		BuyNowLabel:  effectiveBuyNowLabel(p),
		BuyNowHref:   effectiveBuyNowURL(p),
		FullWidth:    p.FullWidth,
	}
	if content == nil {
		return View{}, fmt.Errorf("%w: 请将加购按钮放在商品详情中，按钮会自动使用当前商品", core.ErrIncompleteNode)
	}
	if view.ProjectID == "" {
		return View{}, fmt.Errorf("%w: 当前商品缺少站点工程", core.ErrIncompleteNode)
	}

	rawOptions, err := content.ResolveString("product.options")
	if err != nil {
		return View{}, fmt.Errorf("解析规格维度字段 %q 失败: %w", "product.options", err)
	}
	rawVariants, err := content.ResolveString("product.variants")
	if err != nil {
		return View{}, fmt.Errorf("解析变体组合字段 %q 失败: %w", "product.variants", err)
	}

	groups := productkit.ParseOptionGroups(rawOptions)
	options := productkit.ParseVariantOptions(rawVariants, groups, "", view.ProjectID, view.Lang)
	if len(options) == 0 {
		view.Unavailable = true
		return view, nil
	}
	for _, option := range options {
		view.Rows = append(view.Rows, Row{VariantID: option.ID, Label: option.Labels})
	}
	view.ChooseVariant = len(view.Rows) > 1
	return view, nil
}

func (v View) DeclareFeatures() (attrs, classes []string) {
	if v.CatalogMode {
		return nil, nil
	}
	classes = []string{"btn", "btn-primary"}
	if v.Unavailable {
		return nil, classes
	}
	classes = append(classes, "btn-secondary", "btn-ghost")
	if v.ChooseVariant {
		classes = append(classes, "form-select")
	}
	attrs = []string{"data-purchase-refresh", "data-read-target", "data-site-read", "data-site-cart", "data-write", "data-write-target", "data-write-swap", "data-write-result", "data-write-session", "data-write-status", "data-component-instance"}
	if v.ShowRecentlyViewed {
		attrs = append(attrs, "data-recent-form", "data-write", "data-write-sync", "data-write-session", "data-write-target", "data-write-swap", "data-write-result", "data-write-status")
		classes = append(classes, "btn", "btn-ghost", "btn-sm")
	}
	if v.ShowWishlist || v.ShowCompare {
		attrs = append(attrs, "data-saved-panel")
		classes = append(classes, "btn-sm")
	}
	if v.ShowBuyNow {
		attrs = append(attrs, "data-atc-buy-now")
	}
	return attrs, classes
}

func nodeViewOf(node *core.Node, topLevel bool, ctx *core.RenderContext) (*core.NodeView, error) {
	p, err := core.DecodeProps[Props](node.Props)
	if err != nil {
		return nil, fmt.Errorf("节点 %s: %w", node.ID, err)
	}
	entityType, entityID := ctx.ArchiveEntity()
	if entityType != "product" || entityID == "" {
		return nil, fmt.Errorf("%w: 请将加购按钮放在商品详情中，按钮会自动使用当前商品", core.ErrIncompleteNode)
	}
	allowed := optional.Of(ctx)
	p.ShowShippingProgress = p.ShowShippingProgress && allowed.ShippingProgress
	p.ShowRecentlyViewed = p.ShowRecentlyViewed && allowed.RecentlyViewed
	p.ShowWishlist = p.ShowWishlist && allowed.Wishlist
	p.ShowCompare = p.ShowCompare && allowed.Compare

	view, err := BuildView(&p, ctx.Content, ctx.ProjectID, ctx.Lang)
	if err != nil {
		return nil, fmt.Errorf("节点 %s: %w", node.ID, err)
	}
	// 目录模式：前台只展示商品，不渲染购物车表单（访客看到的是一句"暂不开放购买"）。
	view.ProductID = entityID
	view.CatalogMode = commerceport.CommerceOf(ctx).CatalogMode
	if view.Unavailable || view.CatalogMode {
		p.ShowShippingProgress = false
		p.ShowRecentlyViewed = false
		p.ShowWishlist, p.ShowCompare = false, false
	}
	classes := core.AdvancedClasses(node, &p, ctx, CompileCSS)
	view.ShowShippingProgress = p.ShowShippingProgress
	view.ShowRecentlyViewed = p.ShowRecentlyViewed
	if view.ShowRecentlyViewed {
		for _, row := range view.Rows {
			if len(view.RecentVariants) == 12 {
				break
			}
			view.RecentVariants = append(view.RecentVariants, row.VariantID)
		}
	}
	view.ShowWishlist = p.ShowWishlist
	view.ShowCompare = p.ShowCompare
	core.DeclareViewFeatures(&view, ctx)
	return &core.NodeView{
		Type:     Type,
		Template: "add_to_cart",
		NodeID:   node.ID,
		Classes:  strings.Join(classes, " "),
		TopLevel: topLevel,
		Props:    p,
		V:        view,
	}, nil
}
