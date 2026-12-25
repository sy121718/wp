package pricingtoggle

import (
	"fmt"
	"strings"

	"go_wp/pkg/builder/core"
)

type PlanView struct {
	Name         string
	Desc         string
	MonthlyPrice string
	YearlyPrice  string
	Features     []string
	HasFeatures  bool
	CtaText      string
	CtaURL       string
	HasCTA       bool
	HasURL       bool
	Badge        string
	HasBadge     bool
	Featured     bool
}

type View struct {
	HasPlans      bool
	Plans         []PlanView
	MonthlyPrice  string
	YearlyPrice   string
	MonthlyLabel  string
	YearlyLabel   string
	Badge         string
	BadgeHas      bool
	Monthly       bool
	Prefix        string
	Suffix        string
	MonthlyPeriod string
	YearlyPeriod  string
}

func CompileCSS(id string, p *Props, b *core.CSSBuckets) { compileCSS(id, p, b) }

// DeclareFeatures 登记增强脚本的触发属性。
func (v View) DeclareFeatures() (attrs, classes []string) {
	return []string{"data-pricing-toggle"}, nil
}

func splitFeatures(raw string) []string {
	if strings.TrimSpace(raw) == "" {
		return nil
	}
	parts := strings.FieldsFunc(raw, func(r rune) bool {
		return r == '\n' || r == '\r' || r == ';' || r == '；'
	})
	out := make([]string, 0, len(parts))
	for _, item := range parts {
		if s := strings.TrimSpace(item); s != "" {
			out = append(out, s)
		}
	}
	return out
}

func trimDuplicatePeriod(price, period string) string {
	price = strings.TrimSpace(price)
	period = strings.TrimSpace(period)
	if price == "" || period == "" {
		return price
	}
	lp := strings.ToLower(price)
	ls := strings.ToLower(period)
	if strings.HasSuffix(lp, ls) {
		trimmed := strings.TrimSpace(price[:len(price)-len(period)])
		if trimmed != "" {
			return trimmed
		}
	}
	return price
}

func BuildView(p *Props, siteLink ...func(string) string) View {
	var resolveLink func(string) string
	if len(siteLink) > 0 {
		resolveLink = siteLink[0]
	}
	ml := strings.TrimSpace(p.MonthlyLabel)
	if ml == "" {
		ml = "月付"
	}
	yl := strings.TrimSpace(p.YearlyLabel)
	if yl == "" {
		yl = "年付"
	}
	badge := strings.TrimSpace(p.Badge)
	prefix := strings.TrimSpace(p.PricePrefix)
	suffix := strings.TrimSpace(p.PriceSuffix)

	monthlyPeriod := strings.TrimSpace(p.MonthlyPeriodText)
	if monthlyPeriod == "" {
		if suffix != "" {
			monthlyPeriod = suffix
		} else {
			monthlyPeriod = "/月"
		}
	}
	yearlyPeriod := strings.TrimSpace(p.YearlyPeriodText)
	if yearlyPeriod == "" {
		if suffix != "" {
			yearlyPeriod = suffix
		} else {
			yearlyPeriod = "/月（按年计费）"
		}
	}

	plans := make([]PlanView, 0, len(p.Plans))
	for _, pl := range p.Plans {
		feats := splitFeatures(pl.Features)
		ctaText := strings.TrimSpace(pl.CtaText)
		rawURL := strings.TrimSpace(pl.CtaUrl)
		ctaURL := ""
		if rawURL != "" && core.IsSafeURL(rawURL) {
			ctaURL = core.SiteLinkOrSame(resolveLink, rawURL)
		}
		cardBadge := strings.TrimSpace(pl.Badge)
		plans = append(plans, PlanView{
			Name:         strings.TrimSpace(pl.Name),
			Desc:         strings.TrimSpace(pl.Desc),
			MonthlyPrice: trimDuplicatePeriod(pl.MonthlyPrice, monthlyPeriod),
			YearlyPrice:  trimDuplicatePeriod(pl.YearlyPrice, yearlyPeriod),
			Features:     feats,
			HasFeatures:  len(feats) > 0,
			CtaText:      ctaText,
			CtaURL:       ctaURL,
			HasCTA:       ctaText != "",
			HasURL:       ctaURL != "",
			Badge:        cardBadge,
			HasBadge:     cardBadge != "",
			Featured:     pl.Featured,
		})
	}

	return View{
		HasPlans:      len(plans) > 0,
		Plans:         plans,
		MonthlyPrice:  trimDuplicatePeriod(p.MonthlyPrice, monthlyPeriod),
		YearlyPrice:   trimDuplicatePeriod(p.YearlyPrice, yearlyPeriod),
		MonthlyLabel:  ml,
		YearlyLabel:   yl,
		Badge:         badge,
		BadgeHas:      badge != "",
		Monthly:       p.DefaultPeriod != "yearly",
		Prefix:        prefix,
		Suffix:        suffix,
		MonthlyPeriod: monthlyPeriod,
		YearlyPeriod:  yearlyPeriod,
	}
}

func nodeViewOf(node *core.Node, topLevel bool, ctx *core.RenderContext) (*core.NodeView, error) {
	p, err := core.DecodeProps[Props](node.Props)
	if err != nil {
		return nil, fmt.Errorf("节点 %s props 反序列化失败: %w", node.ID, err)
	}
	classes := core.AdvancedClasses(node, &p, ctx, CompileCSS)
	view := BuildView(&p, ctx.ResolveSiteLink)
	core.DeclareViewFeatures(&view, ctx)
	return &core.NodeView{Type: Type, Template: "pricingtoggle", NodeID: node.ID,
		Classes: strings.Join(classes, " "), TopLevel: topLevel, Props: p, V: view}, nil
}
