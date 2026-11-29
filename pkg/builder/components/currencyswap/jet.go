package currencyswap

import (
	"fmt"
	json "go_wp/pkg/jsonx"
	"strings"

	"go_wp/pkg/builder/core"
)

type View struct {
	FromCurrency, ToCurrency string
	FromAmount, ToAmount     string
	FromLabel, ToLabel       string
	SwapLabel                string
}

func CompileCSS(id string, p *Props, b *core.CSSBuckets) { compileCSS(id, p, b) }

// DeclareFeatures 登记增强脚本的触发属性。
func (v View) DeclareFeatures() (attrs, classes []string) {
	return []string{"data-currency-swap"}, nil
}

func BuildView(p *Props) View {
	fl := strings.TrimSpace(p.FromLabel)
	if fl == "" {
		fl = "付出"
	}
	tl := strings.TrimSpace(p.ToLabel)
	if tl == "" {
		tl = "得到"
	}
	return View{
		FromCurrency: strings.ToUpper(strings.TrimSpace(p.FromCurrency)),
		ToCurrency:   strings.ToUpper(strings.TrimSpace(p.ToCurrency)),
		FromAmount:   strings.TrimSpace(p.FromAmount),
		ToAmount:     strings.TrimSpace(p.ToAmount),
		FromLabel:    fl, ToLabel: tl, SwapLabel: "互换币种",
	}
}

func nodeViewOf(node *core.Node, topLevel bool, ctx *core.RenderContext) (*core.NodeView, error) {
	var p Props
	if len(node.Props) > 0 {
		if err := json.Unmarshal(node.Props, &p); err != nil {
			return nil, fmt.Errorf("节点 %s props 反序列化失败: %w", node.ID, err)
		}
	}
	classes := core.AdvancedClasses(node, &p, ctx, CompileCSS)
	view := BuildView(&p)
	core.ApplyI18n(&view, ctx)
	core.DeclareViewFeatures(&view, ctx)
	return &core.NodeView{Type: Type, Template: "currencyswap", NodeID: node.ID,
		Classes: strings.Join(classes, " "), TopLevel: topLevel, Props: p, V: view}, nil
}
