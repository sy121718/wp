package checkoutform

import (
	_ "embed"
	"fmt"
	"strings"

	ordercontract "go_wp/internal/module/order/contract"
	"go_wp/pkg/builder/components/carticon"
	"go_wp/pkg/builder/core"
)

const Type = "core.checkoutForm"

const (
	maxFields = 32

	maxLabelLen = 60

	maxPlaceholderLen = 120

	maxSubmitLabelLen = 40
)

type Field struct {
	ID string `json:"id,omitempty" l10n:"-"`

	Key string `json:"key" l10n:"-"`

	Label string `json:"label,omitempty" ct:"string,maxlen=60,sec=content,label=标签" l10n:"plain"`

	Required bool `json:"required,omitempty" ct:"bool,sec=content,label=必填"`

	Placeholder string `json:"placeholder,omitempty" ct:"string,maxlen=120,sec=content,label=占位提示" l10n:"plain"`
}

type Props struct {
	ShowShippingProgress bool `json:"showShippingProgress,omitempty" ct:"bool,sec=content,label=显示免邮进度"`
	ShowGiftCard         bool `json:"showGiftCard,omitempty" ct:"bool,sec=content,label=显示礼品卡"`

	Fields []Field `json:"fields,omitempty"`

	SubmitLabel string `json:"submitLabel,omitempty" ct:"string,maxlen=40,sec=content,label=提交按钮文字" l10n:"plain"`

	CollectBilling bool `json:"collectBilling,omitempty" ct:"bool,sec=content,label=收集账单地址"`

	CardBg      string `json:"cardBg,omitempty" ct:"color,maxlen=200,sec=style,label=容器背景色" l10n:"-"`
	InputBg     string `json:"inputBg,omitempty" ct:"color,maxlen=200,sec=style,label=输入框背景色" l10n:"-"`
	BorderColor string `json:"borderColor,omitempty" ct:"color,maxlen=200,sec=style,label=边框颜色" l10n:"-"`
	Radius      string `json:"radius,omitempty" ct:"dimension,maxlen=20,sec=style,label=控件与按钮圆角" l10n:"-"`
	BtnBg       string `json:"btnBg,omitempty" ct:"color,maxlen=200,sec=style,label=提交按钮背景色" l10n:"-"`
	BtnColor    string `json:"btnColor,omitempty" ct:"color,maxlen=200,sec=style,label=提交按钮文字色" l10n:"-"`

	Advanced core.AdvancedProps `json:"advanced" ct:"group"`
}

type Component struct{ core.Atom[Props] }

func (*Component) Actions() []core.ActionSpec {
	return []core.ActionSpec{
		{Key: "back", AllowedKinds: []core.ActionKind{core.ActionPage, core.ActionPresentation, core.ActionInstance}, TargetCapability: "commerce.cart"},
		{Key: "success", AllowedKinds: []core.ActionKind{core.ActionLocal, core.ActionInstance}, TargetCapability: "commerce.checkout.result"},
	}
}
func (*Component) RequiredActions() []string { return nil }
func (*Component) Parts() []core.PartSpec {
	return []core.PartSpec{{Key: "checkout", Capabilities: []string{"commerce.checkout"}}, {Key: "result", Capabilities: []string{"commerce.checkout.result"}}}
}

var Widget = &Component{Atom: core.Atom[Props]{
	Spec: core.AtomSpec[Props]{
		DisplayName:     "结算表单",
		Hint:            "购物车结算：字段来自订单契约，标签与顺序可配",
		PaletteCategory: core.PaletteCategoryBasic,
		DefaultProps: map[string]any{

			"fields":         DefaultFieldProps(),
			"submitLabel":    DefaultSubmitLabel,
			"collectBilling": false,
		},
		TypeName:      Type,
		ValidateExtra: validateExtra,
	},
}}

func DefaultFieldProps() []any {
	fields := ordercontract.CheckoutFormFields()
	out := make([]any, 0, len(fields))
	for _, f := range fields {
		if f.DefaultOn {
			out = append(out, map[string]any{"key": f.Key})
		}
	}
	return out
}

func validateExtra(p *Props, nodeID string) (err error) {
	if len([]rune(p.SubmitLabel)) > maxSubmitLabelLen {
		return fmt.Errorf("提交按钮文字过长（上限 %d 字符）", maxSubmitLabelLen)
	}
	if len(p.Fields) > maxFields {
		return fmt.Errorf("字段数量超出上限 %d", maxFields)
	}
	_, err = resolveSelection(p)
	return err
}

func resolveSelection(p *Props) (selected []ordercontract.CheckoutField, err error) {
	catalog := ordercontract.CheckoutFormFields()
	if len(p.Fields) == 0 {
		for _, f := range catalog {
			if f.DefaultOn {
				selected = append(selected, f)
			}
		}
		if len(selected) == 0 {
			return nil, fmt.Errorf("订单字段清单为空（结算链路没有声明任何可收集字段）")
		}
		return selected, nil
	}

	seen := make(map[string]bool, len(p.Fields))
	selected = make([]ordercontract.CheckoutField, 0, len(p.Fields))
	for i, sel := range p.Fields {
		key := strings.TrimSpace(sel.Key)
		f, ok := ordercontract.CheckoutFieldOf(key)
		if !ok || !f.InForm() {
			return nil, fmt.Errorf("第 %d 个字段 %q 不在订单字段清单里（结算表单只能收集订单契约声明的字段）", i+1, key)
		}
		if seen[key] {
			return nil, fmt.Errorf("第 %d 个字段 %q 重复", i+1, key)
		}
		seen[key] = true
		if len([]rune(sel.Label)) > maxLabelLen {
			return nil, fmt.Errorf("字段 %q 的标签过长（上限 %d 字符）", key, maxLabelLen)
		}
		if len([]rune(sel.Placeholder)) > maxPlaceholderLen {
			return nil, fmt.Errorf("字段 %q 的占位提示过长（上限 %d 字符）", key, maxPlaceholderLen)
		}
		selected = append(selected, f)
	}
	for _, f := range catalog {
		if f.Required && !seen[f.Key] {
			return nil, fmt.Errorf("字段 %q 是结算必填项，不能从表单移除", f.Key)
		}
	}
	return selected, nil
}

//go:embed checkoutform.css
var checkoutformCSS string

func compileCSS(id string, p *Props, b *core.CSSBuckets) {
	sel := "." + core.NodeClass(id)
	cardBg := "transparent"
	inputBg := "var(--sky-c-surface, #fff)"
	borderColor := "var(--sky-c-border-strong, #d1d5db)"
	radius := "var(--sky-radius-md, 6px)"
	btnBg := "var(--sky-btn-bg, var(--sky-checkout-button-bg, #171717))"
	btnColor := "var(--sky-btn-color, #fff)"
	if p != nil {
		if v := strings.TrimSpace(p.CardBg); v != "" {
			cardBg = v
		}
		if v := strings.TrimSpace(p.InputBg); v != "" {
			inputBg = v
		}
		if v := strings.TrimSpace(p.BorderColor); v != "" {
			borderColor = v
		}
		if v := strings.TrimSpace(p.Radius); v != "" {
			radius = v
		}
		if v := strings.TrimSpace(p.BtnBg); v != "" {
			btnBg = v
		}
		if v := strings.TrimSpace(p.BtnColor); v != "" {
			btnColor = v
		}
	}
	vars := map[string]string{
		"cardBg":      cardBg,
		"inputBg":     inputBg,
		"borderColor": borderColor,
		"radius":      radius,
		"btnBg":       btnBg,
		"btnColor":    btnColor,
	}
	styles := checkoutformCSS
	if p != nil && p.ShowShippingProgress {
		styles += carticon.ShippingProgressCSS
	}
	if err := core.ApplyComponentCSSTmpl(b, sel, styles, vars); err != nil {
		core.ReportCSSCompileFailure("checkoutform", err)
	}
}

//go:embed checkoutform.html
var checkoutformTemplate string

func init() {
	core.Register(Widget, nodeViewOf, core.MotionParts{"title": "sky-checkout-legend"})
	core.RegisterTemplate("checkoutform", checkoutformTemplate)
}
