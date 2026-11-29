package pricingtoggle

import (
	"fmt"
	json "go_wp/pkg/jsonx"
	"strings"

	"go_wp/pkg/builder/core"
)

type View struct {
	MonthlyPrice string
	YearlyPrice  string
	MonthlyLabel string
	YearlyLabel  string
	Badge        string
	Monthly      bool
	Prefix       string
	Suffix       string
	BadgeHas     bool
}

func CompileCSS(id string, p *Props, b *core.CSSBuckets) { compileCSS(id, p, b) }

// DeclareFeatures 登记增强脚本的触发属性。
func (v View) DeclareFeatures() (attrs, classes []string) {
	return []string{"data-pricing-toggle"}, nil
}

func BuildView(p *Props) View {
	ml := strings.TrimSpace(p.MonthlyLabel)
	if ml == "" {
		ml = "月付"
	}
	yl := strings.TrimSpace(p.YearlyLabel)
	if yl == "" {
		yl = "年付"
	}
	badge := strings.TrimSpace(p.Badge)
	return View{
		MonthlyPrice: strings.TrimSpace(p.MonthlyPrice),
		YearlyPrice:  strings.TrimSpace(p.YearlyPrice),
		MonthlyLabel: ml, YearlyLabel: yl, Badge: badge, BadgeHas: badge != "",
		Monthly: p.DefaultPeriod != "yearly",
		Prefix:  strings.TrimSpace(p.PricePrefix),
		Suffix:  strings.TrimSpace(p.PriceSuffix),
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
	return &core.NodeView{Type: Type, Template: "pricingtoggle", NodeID: node.ID,
		Classes: strings.Join(classes, " "), TopLevel: topLevel, Props: p, V: view}, nil
}
