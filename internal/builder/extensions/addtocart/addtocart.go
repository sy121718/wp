package addtocart

import (
	_ "embed"
	"fmt"
	json "go_wp/pkg/jsonx"
	"strings"

	"go_wp/pkg/builder/components/carticon"
	"go_wp/pkg/builder/core"
)

const Type = "core.addToCart"

const (
	defaultLabel     = "加入购物车"
	defaultBuyNowURL = "/checkout"

	defaultColor     = "var(--sky-c-primary, #171717)"
	defaultTextColor = "var(--sky-c-surface, #fff)"
	defaultRadius    = "var(--sky-radius-lg, 8px)"
	defaultBuyNowBg  = "var(--sky-c-text, #111827)"
)

type Props struct {
	ShowRecentlyViewed   bool `json:"showRecentlyViewed,omitempty" ct:"bool,sec=content,label=显示最近浏览"`
	ShowShippingProgress bool `json:"showShippingProgress,omitempty" ct:"bool,sec=content,label=显示免邮进度"`
	ShowWishlist         bool `json:"showWishlist,omitempty" ct:"bool,sec=content,label=显示心愿单"`
	ShowCompare          bool `json:"showCompare,omitempty" ct:"bool,sec=content,label=显示商品对比"`

	ShowQuantity bool `json:"showQuantity,omitempty" ct:"bool,sec=content,label=数量输入"`

	Label string `json:"label,omitempty" ct:"string,maxlen=20,sec=content,label=按钮文字" l10n:"plain"`

	ShowBuyNow  bool   `json:"showBuyNow,omitempty" ct:"bool,sec=content,label=显示立即购买"`
	BuyNowLabel string `json:"buyNowLabel,omitempty" ct:"string,maxlen=20,showif=showBuyNow:true,sec=content,label=立即购买文案" l10n:"plain"`
	BuyNowURL   string `json:"buyNowUrl,omitempty" ct:"url,maxlen=200,showif=showBuyNow:true,sec=content,label=立即购买目标页" l10n:"-"`

	Color     string `json:"color,omitempty" ct:"color,maxlen=200,sec=style,label=按钮颜色" l10n:"-"`
	TextColor string `json:"textColor,omitempty" ct:"color,maxlen=200,sec=style,label=按钮文字色" l10n:"-"`
	BuyNowBg  string `json:"buyNowBg,omitempty" ct:"color,maxlen=200,showif=showBuyNow:true,sec=style,label=立即购买底色" l10n:"-"`
	Radius    string `json:"radius,omitempty" ct:"dimension,maxlen=20,sec=style,label=按钮圆角" l10n:"-"`
	FullWidth bool   `json:"fullWidth,omitempty" ct:"bool,sec=style,label=按钮通栏铺满"`

	Advanced core.AdvancedProps `json:"advanced" ct:"group"`
}

var addtocartLegacyKeys = []core.LegacyKey{
	{From: "buttonText", To: "label"},
}

func (p *Props) NormalizeLegacy(raw json.RawMessage) error {
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(raw, &fields); err != nil {
		return err
	}
	for _, key := range []string{"productSource", "productId", "variantId", "source", "optionsField", "variantsField", "currency", "variantMode", "action", "target", "cartTarget"} {
		if _, exists := fields[key]; exists {
			return fmt.Errorf("旧加购接线已停用，请在内容面板点击“改为当前商品加购”（字段 %s）", key)
		}
	}
	return core.ApplyLegacyKeysInto(raw, p, addtocartLegacyKeys)
}

func (p *Props) LegacyKeys() []core.LegacyKey { return addtocartLegacyKeys }

type Component struct{ core.Atom[Props] }

func (c Component) Validate(node *core.Node, ids map[string]bool) error {
	if err := c.Atom.Validate(node, ids); err != nil {
		return err
	}
	if len(node.Actions) > 0 {
		return fmt.Errorf("加购动作固定，请在内容面板点击“改为当前商品加购”清理旧动作")
	}
	return nil
}

// 加购始终读取当前商品的规格与组合，组件库和发布校验共用该声明。
func (c Component) FieldBindings(_ *core.Node) ([]core.FieldRef, error) {
	return []core.FieldRef{
		{EntityType: "product", Field: "options"},
		{EntityType: "product", Field: "variants"},
	}, nil
}

var Widget = Component{Atom: core.Atom[Props]{
	Spec: core.AtomSpec[Props]{
		DisplayName:          "加购按钮",
		Hint:                 "加入购物车（价格与库存由服务校验）",
		PaletteCategory:      core.PaletteCategoryBasic,
		PaletteEntityContext: true,
		DefaultProps:         map[string]any{"showQuantity": false, "label": defaultLabel},
		TypeName:             Type,
	},
}}

func effectiveLabel(p *Props) string {
	return strings.TrimSpace(p.Label)
}

func effectiveBuyNowLabel(p *Props) string {
	return strings.TrimSpace(p.BuyNowLabel)
}

func effectiveBuyNowURL(p *Props) string {
	if p == nil {
		return defaultBuyNowURL
	}
	u := strings.TrimSpace(p.BuyNowURL)
	if u == "" {
		return defaultBuyNowURL
	}
	low := strings.ToLower(u)
	if strings.HasPrefix(low, "javascript:") || strings.HasPrefix(low, "data:") {
		return defaultBuyNowURL
	}
	return u
}

func effectiveColor(p *Props) string {
	if p != nil {
		if c := strings.TrimSpace(p.Color); c != "" {
			return c
		}
	}
	return defaultColor
}

//go:embed addtocart.css
var addToCartCSS string

func compileCSS(id string, p *Props, b *core.CSSBuckets) {
	sel := "." + core.NodeClass(id)
	textColor := defaultTextColor
	radius := defaultRadius
	buyNowBg := defaultBuyNowBg
	fullWidth := false
	if p != nil {
		if c := strings.TrimSpace(p.TextColor); c != "" {
			textColor = c
		}
		if r := strings.TrimSpace(p.Radius); r != "" {
			radius = r
		}
		if c := strings.TrimSpace(p.BuyNowBg); c != "" {
			buyNowBg = c
		}
		fullWidth = p.FullWidth
	}
	vars := map[string]string{
		"color":     effectiveColor(p),
		"textColor": textColor,
		"radius":    radius,
		"buyNowBg":  buyNowBg,
		"fullWidth": core.BoolVar(fullWidth),
	}
	styles := addToCartCSS
	if p != nil && p.ShowShippingProgress {
		styles += carticon.ShippingProgressCSS
	}
	if p != nil && p.ShowRecentlyViewed {
		styles += carticon.RecentPanelCSS
	}
	if p != nil && (p.ShowWishlist || p.ShowCompare) {
		styles += carticon.SavedPanelCSS
	}
	if err := core.ApplyComponentCSSTmpl(b, sel, styles, vars); err != nil {
		core.ReportCSSCompileFailure("addToCart", err)
	}
}

//go:embed add_to_cart.html
var addToCartTemplate string

//go:embed assets/enhance.js
var enhanceJS string

func init() {
	core.Register(Widget, nodeViewOf)
	core.RegisterTemplate("add_to_cart", addToCartTemplate)
	core.RegisterEnhanceBlock(core.EnhanceBlock{
		Fns:    []string{"initAddToCartSteppers"},
		Feats:  []string{"data-purchase-refresh", "data-atc-stepper", "data-atc-buy-now"},
		Source: enhanceJS,
	})
}
