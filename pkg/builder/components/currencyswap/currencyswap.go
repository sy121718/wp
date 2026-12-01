// Package currencyswap 实现币种兑换翻转：点击中间箭头，上下两块互换并重新计算。
//
// 语料来源 Motion Prompt #1-242（Currency swap flip）：箭头用弹簧转半圈，
// 付出方与接收方互换，两边金额重算。汇率计算属于业务，组件负责展示与交互，
// 换算结果由宿主监听 sky:currencyswap 后回填。
package currencyswap

import (
	_ "embed"
	"fmt"
	json "go_wp/pkg/jsonx"
	"strings"

	"go_wp/pkg/builder/core"
)

const Type = "core.currencyswap"

func init() {
	core.Register(&Component{}, nodeViewOf)
	core.RegisterTemplate("currencyswap", currencyswapTemplate)
	core.RegisterEnhanceBlock(core.EnhanceBlock{
		Fns: []string{"initCurrencySwaps"}, Feats: []string{"data-currency-swap"}, Source: enhanceJS,
	})
}

type Component struct{}

func (c *Component) Type() string           { return Type }
func (c *Component) Translatable() []string { return []string{"fromLabel", "toLabel"} }
func (c *Component) PropsSpec() any         { return &Props{} }

func (c *Component) Palette() core.PaletteMeta {
	return core.PaletteMeta{
		Type: Type, Category: core.PaletteCategoryBasic,
		DefaultProps: map[string]any{
			"fromCurrency": "CNY", "toCurrency": "USD",
			"fromAmount": "1000", "toAmount": "138.5",
			"fromLabel": "付出", "toLabel": "得到",
		},
		DisplayName: "币种兑换", Hint: "上下互换翻转",
	}
}

type Props struct {
	FromCurrency string `json:"fromCurrency,omitempty" ct:"text,maxlen=8,sec=content,label=付出币种"`

	ToCurrency string `json:"toCurrency,omitempty" ct:"text,maxlen=8,sec=content,label=得到币种"`

	FromAmount string `json:"fromAmount,omitempty" ct:"text,maxlen=20,sec=content,label=付出金额"`

	ToAmount string `json:"toAmount,omitempty" ct:"text,maxlen=20,sec=content,label=得到金额"`

	FromLabel string `json:"fromLabel,omitempty" ct:"text,maxlen=10,sec=content,label=付出标签"`

	ToLabel string `json:"toLabel,omitempty" ct:"text,maxlen=10,sec=content,label=得到标签"`

	AccentColor string `json:"accentColor,omitempty" ct:"color,maxlen=200,sec=style,label=箭头颜色"`

	CardBg string `json:"cardBg,omitempty" ct:"color,maxlen=200,sec=style,label=卡片底色"`

	AmountColor string `json:"amountColor,omitempty" ct:"color,maxlen=200,sec=style,label=金额颜色"`

	Advanced core.AdvancedProps `json:"advanced" ct:"group"`
}

func (c *Component) Validate(node *core.Node, ids map[string]bool) (err error) {
	if err = core.ValidateNodeID(node.ID, node.Name, ids); err != nil {
		return err
	}
	if len(node.Children) > 0 {
		return fmt.Errorf("节点 %s: 币种兑换为原子组件，不允许子节点", node.ID)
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
	if strings.TrimSpace(p.FromCurrency) == "" || strings.TrimSpace(p.ToCurrency) == "" {
		return fmt.Errorf("%w: 节点 %s: 币种兑换需要两个币种", core.ErrIncompleteNode, node.ID)
	}
	return nil
}

//go:embed currencyswap.css
var currencyswapCSS string

func compileCSS(id string, p *Props, b *core.CSSBuckets) {
	sel := "." + core.NodeClass(id)
	vars := map[string]string{
		"accent":  orDefault(p.AccentColor, "var(--sky-c-primary, #2563eb)"),
		"card_bg": orDefault(p.CardBg, "var(--sky-c-surface, #fff)"),
		"amount":  orDefault(p.AmountColor, "var(--sky-c-text, #111827)"),
	}
	if err := core.ApplyComponentCSSTmpl(b, sel, currencyswapCSS, vars); err != nil {
		panic(fmt.Sprintf("currencyswap 组件样式解析失败: %v", err))
	}
}

func orDefault(v, fallback string) string {
	if strings.TrimSpace(v) == "" {
		return fallback
	}
	return v
}

//go:embed currencyswap.jet
var currencyswapTemplate string

//go:embed assets/enhance.js
var enhanceJS string
