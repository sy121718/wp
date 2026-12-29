// Package minicart 实现开箱即用的 Mini-Cart 侧滑抽屉：
// 复用站点购物车接口契约（/api/site/cart）与 data-site-cart 写入/刷新脚本，
// 加购成功后由自身增强脚本无刷新滑出，展示小计与去结算入口。
package minicart

import (
	_ "embed"
	"fmt"
	"strings"

	"go_wp/pkg/builder/core"
)

const Type = "core.miniCart"

const (
	cartViewPath = "/api/site/cart"
	defaultIcon  = "shopping-cart"
	defaultLabel = "购物车"
)

func init() {
	core.Register(Widget, nodeViewOf, core.MotionParts{"icon": "sky-minicart-glyph", "title": "sky-minicart-title", "value": "sky-minicart-count"})
	core.RegisterTemplate("minicart", minicartTemplate)
	core.RegisterEnhanceBlock(core.EnhanceBlock{
		Fns:    []string{"initMiniCarts"},
		Feats:  []string{"data-mini-cart"},
		Source: enhanceJS,
	})
}

type Props struct {
	Label string `json:"label,omitempty" ct:"string,maxlen=20,sec=content,label=抽屉标题" l10n:"plain"`

	Icon string `json:"icon,omitempty" ct:"icon,sec=style,label=图标" l10n:"-"`

	ShowLabel bool `json:"showLabel,omitempty" ct:"bool,sec=content,label=显示文字"`

	ShowCount bool `json:"showCount,omitempty" ct:"bool,sec=content,label=件数角标"`

	// DisableAutoOpen 关闭「加购成功后自动滑出」；默认开启（零值即可自动滑出）。
	DisableAutoOpen bool `json:"disableAutoOpen,omitempty" ct:"bool,sec=content,label=加购时不自动滑出"`

	DrawerSide string `json:"drawerSide,omitempty" ct:"select,right=右侧,left=左侧,default=right,sec=style,label=抽屉方向" l10n:"-"`

	// CheckoutURL 是没有配置 checkout 动作时的去结算链接兜底。
	CheckoutURL string `json:"checkoutUrl,omitempty" ct:"url,maxlen=200,sec=content,label=去结算链接" l10n:"-"`

	AccentColor string `json:"accentColor,omitempty" ct:"color,maxlen=200,sec=style,label=结算按钮色" l10n:"-"`

	Advanced core.AdvancedProps `json:"advanced" ct:"group"`
}

type Component struct{ core.Atom[Props] }

func (*Component) Actions() []core.ActionSpec {
	return []core.ActionSpec{{
		Key: "checkout", AllowedKinds: []core.ActionKind{core.ActionPage, core.ActionPresentation, core.ActionInstance},
		TargetCapability: "commerce.checkout",
	}}
}

func (*Component) Parts() []core.PartSpec {
	return []core.PartSpec{{Key: "cart", Capabilities: []string{"commerce.cart"}}}
}

var Widget = &Component{Atom: core.Atom[Props]{
	Spec: core.AtomSpec[Props]{
		TypeName:        Type,
		DisplayName:     "Mini-Cart 侧滑抽屉",
		Hint:            "加购后自动滑出的迷你购物车，展示小计与去结算入口",
		PaletteCategory: core.PaletteCategoryCommerce,
		PaletteIcon:     "shopping-cart",
		DefaultProps: map[string]any{
			"label":       defaultLabel,
			"icon":        defaultIcon,
			"showCount":   true,
			"drawerSide":  "right",
			"checkoutUrl": "/checkout",
		},
		ContentKeys:   []string{"label"},
		ValidateExtra: validateProps,
	},
}}

func validateProps(p *Props, nodeID string) error {
	switch strings.TrimSpace(p.DrawerSide) {
	case "", "right", "left":
	default:
		return fmt.Errorf("抽屉方向 %q 无效（可选 right/left）", p.DrawerSide)
	}
	if url := strings.TrimSpace(p.CheckoutURL); url != "" && !core.IsSafeURL(url) {
		return fmt.Errorf("去结算链接 %q 不安全", p.CheckoutURL)
	}
	return nil
}

func iconSVG(p *Props) string {
	name := strings.TrimSpace(p.Icon)
	if name == "" {
		name = defaultIcon
	}
	if svg, ok := core.IconSVG(name); ok {
		return svg
	}
	if svg, ok := core.IconSVG(defaultIcon); ok {
		return svg
	}
	return ""
}

func effectiveAccent(p *Props) string {
	if c := strings.TrimSpace(p.AccentColor); c != "" {
		return c
	}
	return "var(--sky-c-primary, #2563eb)"
}

//go:embed minicart.css
var minicartCSS string

func compileCSS(id string, p *Props, b *core.CSSBuckets) {
	if err := core.ApplyComponentCSSTmpl(b, "."+core.NodeClass(id), minicartCSS, map[string]string{
		"accent": effectiveAccent(p),
	}); err != nil {
		core.ReportCSSCompileFailure("minicart", err)
	}
}

//go:embed minicart.html
var minicartTemplate string

//go:embed assets/enhance.js
var enhanceJS string
