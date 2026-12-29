package orderlist

import (
	_ "embed"
	"strings"

	"go_wp/pkg/builder/core"
)

const Type = "core.orderList"

const OrdersPath = "/api/site/orders"

const (
	defaultPageSize = 10
)

type Props struct {
	ShowOrderTracking bool   `json:"showOrderTracking,omitempty" ct:"bool,sec=content,label=显示包裹物流轨迹"`
	ShowReorder       bool   `json:"showReorder,omitempty" ct:"bool,sec=content,label=允许再次购买"`
	Title             string `json:"title,omitempty" ct:"string,maxlen=40,sec=content,label=标题" l10n:"plain"`

	ShowTitle bool `json:"showTitle,omitempty" ct:"bool,sec=content,label=显示标题"`

	PageSize int `json:"pageSize,omitempty" ct:"int,min=1,max=50,default=10,sec=content,label=每页条数"`

	Color string `json:"color,omitempty" ct:"color,maxlen=200,sec=style,label=强调色" l10n:"-"`

	CardBg string `json:"cardBg,omitempty" ct:"color,maxlen=200,sec=style,label=卡片背景色" l10n:"-"`

	BorderColor string `json:"borderColor,omitempty" ct:"color,maxlen=200,sec=style,label=边框颜色" l10n:"-"`

	Radius string `json:"radius,omitempty" ct:"dimension,maxlen=20,sec=style,label=卡片圆角" l10n:"-"`

	BtnRadius string `json:"btnRadius,omitempty" ct:"dimension,maxlen=20,sec=style,label=按钮圆角" l10n:"-"`

	Advanced core.AdvancedProps `json:"advanced" ct:"group"`
}

type Component struct{ core.Atom[Props] }

func (*Component) Actions() []core.ActionSpec {
	return []core.ActionSpec{
		{Key: "login", AllowedKinds: []core.ActionKind{core.ActionPage, core.ActionPresentation, core.ActionInstance}, TargetCapability: "user.login"},
		{Key: "cart", AllowedKinds: []core.ActionKind{core.ActionPage, core.ActionPresentation, core.ActionInstance}, TargetCapability: "commerce.cart"},
	}
}
func (*Component) RequiredActions() []string { return nil }
func (*Component) Parts() []core.PartSpec {
	return []core.PartSpec{{Key: "list", Capabilities: []string{"commerce.orders"}}, {Key: "detail", Capabilities: []string{"commerce.order.detail"}}, {Key: "return", Capabilities: []string{"commerce.order.return"}}, {Key: "result", Capabilities: []string{"commerce.order.return.result"}}}
}

var Widget = &Component{Atom: core.Atom[Props]{
	Spec: core.AtomSpec[Props]{
		DisplayName:     "订单与售后",
		Hint:            "订单列表、详情、退货申请与进度，自动衔接完整流程",
		PaletteCategory: core.PaletteCategoryBasic,
		DefaultProps: map[string]any{
			"showTitle": true,
			"pageSize":  10,
		},
		TypeName: Type,
	},
}}

func effectiveTitle(p *Props) string {
	if t := strings.TrimSpace(p.Title); t != "" {
		return t
	}
	return ""
}

func effectivePageSize(p *Props) int {
	if p.PageSize <= 0 {
		return defaultPageSize
	}
	if p.PageSize > 50 {
		return 50
	}
	return p.PageSize
}

func effectiveColor(p *Props) string {
	if c := strings.TrimSpace(p.Color); c != "" {
		return c
	}
	return "var(--sky-c-text, #111827)"
}

//go:embed orderlist.css
var orderListCSS string

func compileCSS(id string, p *Props, b *core.CSSBuckets) {
	sel := "." + core.NodeClass(id)
	cardBg := "var(--sky-c-surface, #fff)"
	borderColor := "var(--sky-c-border, #e5e7eb)"
	radius := "12px"
	btnRadius := "8px"
	if p != nil {
		if v := strings.TrimSpace(p.CardBg); v != "" {
			cardBg = v
		}
		if v := strings.TrimSpace(p.BorderColor); v != "" {
			borderColor = v
		}
		if v := strings.TrimSpace(p.Radius); v != "" {
			radius = v
		}
		if v := strings.TrimSpace(p.BtnRadius); v != "" {
			btnRadius = v
		}
	}
	vars := map[string]string{
		"color":       effectiveColor(p),
		"cardBg":      cardBg,
		"borderColor": borderColor,
		"radius":      radius,
		"btnRadius":   btnRadius,
	}
	if err := core.ApplyComponentCSSTmpl(b, sel, orderListCSS, vars); err != nil {

		core.ReportCSSCompileFailure("orderList", err)
	}

}

//go:embed orders_widget.html
var orderListTemplate string

func init() {
	core.Register(Widget, nodeViewOf, core.MotionParts{"title": "sky-orders-title"})
	core.RegisterTemplate("orders_widget", orderListTemplate)
}
