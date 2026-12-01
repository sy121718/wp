// Package pricingtoggle 实现价格方案切换：月付/年付切换时价格滚动变化。
//
// 语料来源 Motion Prompt #1-031（Price plan toggle）：切换计费周期时
// 价格数字滚动到新值、优惠标注出现。
package pricingtoggle

import (
	_ "embed"
	"fmt"
	json "go_wp/pkg/jsonx"
	"strings"

	"go_wp/pkg/builder/core"
)

const Type = "core.pricingtoggle"

func init() {
	core.Register(&Component{}, nodeViewOf)
	core.RegisterTemplate("pricingtoggle", pricingtoggleTemplate)
	core.RegisterEnhanceBlock(core.EnhanceBlock{
		Fns: []string{"initPricingToggles"}, Feats: []string{"data-pricing-toggle"}, Source: enhanceJS,
	})
}

type Component struct{}

func (c *Component) Type() string           { return Type }
func (c *Component) Translatable() []string { return []string{"monthlyLabel", "yearlyLabel", "badge"} }
func (c *Component) PropsSpec() any         { return &Props{} }

func (c *Component) Palette() core.PaletteMeta {
	return core.PaletteMeta{
		Type: Type, Category: core.PaletteCategoryBasic,
		DefaultProps: map[string]any{
			"monthlyPrice": "99", "yearlyPrice": "990",
			"monthlyLabel": "月付", "yearlyLabel": "年付", "badge": "省 17%",
			"defaultPeriod": "monthly",
		},
		DisplayName: "价格切换", Hint: "月付/年付切换",
	}
}

type Props struct {
	MonthlyPrice string `json:"monthlyPrice,omitempty" ct:"text,maxlen=20,sec=content,label=月付价格"`

	YearlyPrice string `json:"yearlyPrice,omitempty" ct:"text,maxlen=20,sec=content,label=年付价格"`

	MonthlyLabel string `json:"monthlyLabel,omitempty" ct:"text,maxlen=10,sec=content,label=月付按钮"`

	YearlyLabel string `json:"yearlyLabel,omitempty" ct:"text,maxlen=10,sec=content,label=年付按钮"`

	Badge string `json:"badge,omitempty" ct:"text,maxlen=10,sec=content,label=年付角标"`

	DefaultPeriod string `json:"defaultPeriod,omitempty" ct:"select,monthly=月付,yearly=年付,default=monthly,sec=content,label=默认周期"`

	PricePrefix string `json:"pricePrefix,omitempty" ct:"text,maxlen=6,sec=content,label=价格前缀"`

	PriceSuffix string `json:"priceSuffix,omitempty" ct:"text,maxlen=10,sec=content,label=价格后缀"`

	ActiveColor string `json:"activeColor,omitempty" ct:"color,maxlen=200,sec=style,label=选中颜色"`

	PriceColor string `json:"priceColor,omitempty" ct:"color,maxlen=200,sec=style,label=价格颜色"`

	Advanced core.AdvancedProps `json:"advanced" ct:"group"`
}

func (c *Component) Validate(node *core.Node, ids map[string]bool) (err error) {
	if err = core.ValidateNodeID(node.ID, node.Name, ids); err != nil {
		return err
	}
	if len(node.Children) > 0 {
		return fmt.Errorf("节点 %s: 价格切换为原子组件，不允许子节点", node.ID)
	}
	var p Props
	if len(node.Props) > 0 {
		if err = json.Unmarshal(node.Props, &p); err != nil {
			return fmt.Errorf("节点 %s props 反序列化失败: %w", node.ID, err)
		}
	}
	if adv := core.AdvancedOf(&p); adv != nil {
		if err = core.ValidateAdvanced(adv, node.ID, ids); err != nil {
			return err
		}
	}
	if err = core.ValidateSpec(&p, node.ID); err != nil {
		return err
	}
	if strings.TrimSpace(p.MonthlyPrice) == "" || strings.TrimSpace(p.YearlyPrice) == "" {
		return fmt.Errorf("%w: 节点 %s: 价格切换需要月付与年付价格", core.ErrIncompleteNode, node.ID)
	}
	return nil
}

//go:embed pricingtoggle.css
var pricingtoggleCSS string

func compileCSS(id string, p *Props, b *core.CSSBuckets) {
	sel := "." + core.NodeClass(id)
	vars := map[string]string{
		"active":      orDefault(p.ActiveColor, "var(--sky-c-primary, #2563eb)"),
		"price_color": orDefault(p.PriceColor, "var(--sky-c-text, #111827)"),
	}
	if err := core.ApplyComponentCSSTmpl(b, sel, pricingtoggleCSS, vars); err != nil {
		panic(fmt.Sprintf("pricingtoggle 组件样式解析失败: %v", err))
	}
}

func orDefault(v, fallback string) string {
	if strings.TrimSpace(v) == "" {
		return fallback
	}
	return v
}

//go:embed pricingtoggle.jet
var pricingtoggleTemplate string

//go:embed assets/enhance.js
var enhanceJS string
