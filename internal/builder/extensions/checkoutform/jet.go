package checkoutform

import (
	"fmt"
	"strings"

	"go_wp/internal/builder/commerceport"
	ordercontract "go_wp/internal/module/order/contract"
	"go_wp/pkg/builder/core"
	"go_wp/pkg/builder/optional"
)

const DefaultSubmitLabel = "提交订单"

var groupTitles = map[string]string{
	ordercontract.CheckoutGroupContact:  "联系信息",
	ordercontract.CheckoutGroupShipping: "收货地址",
	ordercontract.CheckoutGroupBilling:  "账单地址",
}

func groupTitleOf(group string) string {
	if t, ok := groupTitles[group]; ok {
		return t
	}
	return group
}

// groupTitleKeyOf 给已知分组一个完整短 key；模板用 t(TitleKey, Title) 取译文。
func groupTitleKeyOf(group string) string {
	switch group {
	case ordercontract.CheckoutGroupContact:
		return "grpcontact"
	case ordercontract.CheckoutGroupShipping:
		return "grpshipping"
	case ordercontract.CheckoutGroupBilling:
		return "grpbilling"
	}
	return ""
}

type OptionView struct {
	Code     string
	Label    string
	Selected bool
}

type FieldView struct {
	Key string

	Label string

	Type string

	Required bool

	Placeholder string

	Wide bool

	Options []OptionView
}

type GroupView struct {
	Key string

	// Title 只是缺词兜底，译文由模板用 TitleKey 取。
	Title    string
	TitleKey string

	Fields []FieldView
}

type View struct {
	ShowShippingProgress bool
	ShowGiftCard         bool

	ProjectID        string
	Locale           string
	BackAction       core.ResolvedAction
	SuccessAction    core.ResolvedAction
	HasBackAction    bool
	HasSuccessAction bool

	Unavailable bool

	SubmitLabel string

	Groups []GroupView
}

func BuildView(p *Props, ctx *core.RenderContext) (View, error) {
	projectID := ""
	lang := ""
	var countries []commerceport.CheckoutCountry
	defaultCountry := ""
	if ctx != nil {
		projectID = strings.TrimSpace(ctx.ProjectID)
		lang = strings.TrimSpace(ctx.Lang)
		checkout := commerceport.CheckoutOf(ctx)
		countries = checkout.Countries
		defaultCountry = strings.TrimSpace(checkout.DefaultCountry)
	}
	if projectID == "" {
		return View{Unavailable: true}, nil
	}

	selected, err := resolveSelection(p)
	if err != nil {
		return View{}, err
	}

	needCountries := false
	for _, f := range selected {
		if f.Type == ordercontract.CheckoutFieldCountry {
			needCountries = true
			break
		}
	}
	if needCountries && len(countries) == 0 {
		return View{}, fmt.Errorf("结算表单缺少国家选项：构建期未注入国家清单（core.checkoutForm 消费 RenderContext.Checkout.Countries）")
	}

	overrides := make(map[string]Field, len(p.Fields))
	for _, f := range p.Fields {
		overrides[strings.TrimSpace(f.Key)] = f
	}

	groups := make([]GroupView, 0, 3)
	index := make(map[string]int, 3)
	for _, f := range selected {
		if f.Group == ordercontract.CheckoutGroupBilling && !p.CollectBilling {
			continue
		}
		gi, ok := index[f.Group]
		if !ok {
			gi = len(groups)
			index[f.Group] = gi
			groups = append(groups, GroupView{Key: f.Group, Title: groupTitleOf(f.Group), TitleKey: groupTitleKeyOf(f.Group)})
		}
		groups[gi].Fields = append(groups[gi].Fields, fieldViewOf(f, overrides[f.Key], countries, defaultCountry))
	}

	submit := strings.TrimSpace(p.SubmitLabel)
	return View{
		ShowShippingProgress: p.ShowShippingProgress && optional.Of(ctx).ShippingProgress,
		ShowGiftCard:         p.ShowGiftCard && optional.Of(ctx).GiftCard,
		ProjectID:            projectID,
		Locale:               lang,
		SubmitLabel:          submit,
		Groups:               groups,
	}, nil
}

func (v *View) ResolveActions(node *core.Node, ctx *core.RenderContext) error {
	for _, key := range []string{"back", "success"} {
		if _, ok := node.Actions[key]; !ok {
			continue
		}
		action, err := ctx.ResolveAction(node, key)
		if err != nil {
			return err
		}
		if key == "back" {
			v.BackAction, v.HasBackAction = action, true
		} else {
			v.SuccessAction, v.HasSuccessAction = action, true
		}
	}
	return nil
}

func fieldViewOf(f ordercontract.CheckoutField, override Field, countries []commerceport.CheckoutCountry, defaultCountry string) FieldView {
	label := f.Label
	if override.Label = strings.TrimSpace(override.Label); override.Label != "" {
		label = override.Label
	}

	required := f.Required || override.Required
	view := FieldView{
		Key:         f.Key,
		Label:       label,
		Type:        string(f.Type),
		Required:    required,
		Placeholder: strings.TrimSpace(override.Placeholder),
		Wide:        f.Type == ordercontract.CheckoutFieldTextarea,
	}
	if f.Type == ordercontract.CheckoutFieldCountry {
		view.Options = countryOptionsOf(countries, defaultCountry)
	}
	return view
}

func countryOptionsOf(countries []commerceport.CheckoutCountry, defaultCountry string) []OptionView {
	out := make([]OptionView, 0, len(countries))
	for _, c := range countries {
		code := strings.TrimSpace(c.Code)
		if code == "" {
			continue
		}
		label := strings.TrimSpace(c.Label)
		if label == "" {
			label = code
		}
		out = append(out, OptionView{
			Code:     code,
			Label:    label,
			Selected: defaultCountry != "" && strings.EqualFold(code, defaultCountry),
		})
	}
	return out
}

func CompileCSS(id string, p *Props, b *core.CSSBuckets) {
	compileCSS(id, p, b)
}

func (v View) DeclareFeatures() (attrs, classes []string) {
	if v.Unavailable {
		return nil, nil
	}
	attrs = []string{"data-read-target", "data-write", "data-site-read", "data-site-cart", "data-write-target", "data-write-swap", "data-write-result", "data-write-session", "data-write-status", "data-component-instance", "data-component-part"}
	if v.ShowGiftCard {
		attrs = append(attrs, "data-gift-pay")
	}
	if v.HasBackAction || v.HasSuccessAction {
		attrs = append(attrs, "data-component-action")
	}
	classes = []string{"btn", "btn-primary", "btn-secondary", "form-input", "form-select"}
	if v.HasBackAction {
		classes = append(classes, "btn-ghost")
	}
	for _, group := range v.Groups {
		for _, field := range group.Fields {
			if field.Type == "textarea" {
				return attrs, append(classes, "form-textarea")
			}
		}
	}
	return attrs, classes
}

func nodeViewOf(node *core.Node, topLevel bool, ctx *core.RenderContext) (*core.NodeView, error) {
	p, err := core.DecodeProps[Props](node.Props)
	if err != nil {
		return nil, err
	}
	view, err := BuildView(&p, ctx)
	if err != nil {
		return nil, fmt.Errorf("节点 %s: %w", node.ID, err)
	}
	if err := view.ResolveActions(node, ctx); err != nil {
		return nil, fmt.Errorf("节点 %s: %w", node.ID, err)
	}
	p.ShowShippingProgress = view.ShowShippingProgress && !view.Unavailable
	classes := core.AdvancedClasses(node, &p, ctx, CompileCSS)
	core.DeclareViewFeatures(view, ctx)
	return &core.NodeView{
		Type:     Type,
		Template: "checkoutform",
		NodeID:   node.ID,
		Classes:  strings.Join(classes, " "),
		TopLevel: topLevel,
		Props:    p,
		V:        view,
	}, nil
}
