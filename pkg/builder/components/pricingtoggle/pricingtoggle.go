// Package pricingtoggle 实现 SaaS 多档联动定价套餐组与单值价格切换。
//
// 支持两种形态：
//  1. 多档联动定价表（Plans 非空，Palette 默认 3 栏 SaaS 套餐卡）：顶部胶囊切换月付/年付时，
//     所有套餐卡的价格与计费周期文案同步切换，支持单卡主推高亮、角标、权益对勾清单与行动按钮；
//  2. 存量单值价格切换（Plans 为空且配置了 MonthlyPrice / YearlyPrice）：保留单数字展示与跳动。
package pricingtoggle

import (
	_ "embed"
	"fmt"
	"strconv"
	"strings"

	"go_wp/pkg/builder/core"
)

const Type = "core.pricingtoggle"

const (
	maxPlans    = 12
	defaultCols = 3
	minCols     = 1
	maxCols     = 4
)

func init() {
	core.Register(&Component{}, nodeViewOf, core.MotionParts{"price": "sky-pt-price", "badge": "sky-pt-badge"})
	core.RegisterTemplate("pricingtoggle", pricingtoggleTemplate)
	core.RegisterEnhanceBlock(core.EnhanceBlock{
		Fns: []string{"initPricingToggles"}, Feats: []string{"data-pricing-toggle"}, Source: enhanceJS,
	})
}

type Component struct{}

func (c *Component) Type() string { return Type }

func (c *Component) PropsSpec() any { return &Props{} }

func (c *Component) AlignedRepeater() core.AlignedRepeaterSpec {
	return core.AlignedRepeaterSpec{
		AlignKey: "plans", Field: "name", Noun: "套餐", Label: "套餐名称", AddText: "+ 添加定价套餐",
		Extra: []core.RepeaterExtra{
			{Key: "desc", Label: "套餐简介", Kind: "text"},
			{Key: "monthlyPrice", Label: "月付价格", Kind: "text"},
			{Key: "yearlyPrice", Label: "年付价格", Kind: "text"},
			{Key: "features", Label: "权益清单(换行或分号分隔)", Kind: "text"},
			{Key: "ctaText", Label: "按钮文案", Kind: "text"},
			{Key: "ctaUrl", Label: "按钮链接", Kind: "url"},
			{Key: "badge", Label: "套餐角标", Kind: "text"},
			{Key: "featured", Label: "主推高亮"},
		},
		Plain: true,
	}
}

func (c *Component) Palette() core.PaletteMeta {
	return core.PaletteMeta{
		Type: Type, Category: core.PaletteCategoryBasic,
		DefaultProps: map[string]any{
			"monthlyLabel":      "月付",
			"yearlyLabel":       "年付",
			"badge":             "省 20%",
			"defaultPeriod":     "monthly",
			"pricePrefix":       "¥",
			"monthlyPeriodText": "/月",
			"yearlyPeriodText":  "/月（按年计费）",
			"columns":           3,
			"plans": []any{
				map[string]any{
					"name":         "Starter 个人版",
					"desc":         "适合独立创作者与个人项目起步",
					"monthlyPrice": "29",
					"yearlyPrice":  "24",
					"features":     "最多 3 个线上站点;基础可视化组件库;自动 SSL 证书与 CDN;社区工单支持",
					"ctaText":      "免费试用",
					"ctaUrl":       "/signup",
				},
				map[string]any{
					"name":         "Pro 专业版",
					"desc":         "适合高速成长的团队与品牌官网",
					"monthlyPrice": "99",
					"yearlyPrice":  "79",
					"features":     "无限站点与自定义域名;全量高级交互组件与动效;多语言内容翻译与静态发布;团队协作权限与版本回滚;7×24 优先技术支持",
					"ctaText":      "立即开始",
					"ctaUrl":       "/signup",
					"badge":        "最受欢迎",
					"featured":     true,
				},
				map[string]any{
					"name":         "Business 企业版",
					"desc":         "适合大型组织与多品牌矩阵治理",
					"monthlyPrice": "299",
					"yearlyPrice":  "239",
					"features":     "包含专业版全部能力;SSO 单点登录与细粒度审计;独立边缘节点与 SLA 99.99%;专属解决方案架构师陪跑",
					"ctaText":      "联系销售",
					"ctaUrl":       "/contact",
				},
			},
		},
		DisplayName: "定价套餐表", Hint: "月付/年付多档联动",
		ContentKeys: []string{"plans", "pricePrefix", "monthlyLabel", "yearlyLabel", "badge", "monthlyPeriodText", "yearlyPeriodText"},
	}
}

// Plan 是单个 SaaS 定价套餐档位。
type Plan struct {
	ID string `json:"id,omitempty" l10n:"-"`

	Name string `json:"name,omitempty" l10n:"plain"`

	Desc string `json:"desc,omitempty" ct:"text,maxlen=120,sec=content,label=套餐简介" l10n:"text,maxRunes=120"`

	MonthlyPrice string `json:"monthlyPrice,omitempty" ct:"text,maxlen=20,sec=content,label=月付价格" l10n:"-"`

	YearlyPrice string `json:"yearlyPrice,omitempty" ct:"text,maxlen=20,sec=content,label=年付价格" l10n:"-"`

	Features string `json:"features,omitempty" ct:"text,maxlen=600,sec=content,label=权益清单" l10n:"text"`

	CtaText string `json:"ctaText,omitempty" ct:"text,maxlen=40,sec=content,label=按钮文案" l10n:"text,maxRunes=40"`

	CtaUrl string `json:"ctaUrl,omitempty" ct:"url,sec=content,label=按钮链接" l10n:"-"`

	Badge string `json:"badge,omitempty" ct:"text,maxlen=20,sec=content,label=套餐角标" l10n:"text"`

	Featured bool `json:"featured,omitempty" ct:"bool,sec=content,label=主推高亮"`
}

type Props struct {
	Plans []Plan `json:"plans,omitempty"`

	MonthlyLabel string `json:"monthlyLabel,omitempty" ct:"text,maxlen=30,sec=content,label=月付按钮" l10n:"text,maxRunes=30"`

	YearlyLabel string `json:"yearlyLabel,omitempty" ct:"text,maxlen=30,sec=content,label=年付按钮" l10n:"text"`

	Badge string `json:"badge,omitempty" ct:"text,maxlen=20,sec=content,label=年付优惠角标" l10n:"text"`

	DefaultPeriod string `json:"defaultPeriod,omitempty" ct:"select,monthly=月付,yearly=年付,default=monthly,sec=content,label=默认周期" l10n:"-"`

	PricePrefix string `json:"pricePrefix,omitempty" ct:"text,maxlen=10,sec=content,label=货币前缀" l10n:"-"`

	MonthlyPeriodText string `json:"monthlyPeriodText,omitempty" ct:"text,maxlen=30,sec=content,label=月付周期文案" l10n:"text"`

	YearlyPeriodText string `json:"yearlyPeriodText,omitempty" ct:"text,maxlen=30,sec=content,label=年付周期文案" l10n:"text,maxRunes=30"`

	// 兼容存量单值价格切换字段（当 Plans 为空时启用单值模式）。
	MonthlyPrice string `json:"monthlyPrice,omitempty" ct:"text,maxlen=20,sec=content,label=单值月付价格" l10n:"-"`

	YearlyPrice string `json:"yearlyPrice,omitempty" ct:"text,maxlen=20,sec=content,label=单值年付价格" l10n:"-"`

	PriceSuffix string `json:"priceSuffix,omitempty" ct:"text,maxlen=20,sec=content,label=单值价格后缀" l10n:"text"`

	Columns int `json:"columns,omitempty" ct:"select,1=一列,2=两列,3=三列,4=四列,default=3,sec=layout,label=桌面列数"`

	ActiveColor string `json:"activeColor,omitempty" ct:"color,maxlen=200,sec=style,label=开关选中色" l10n:"-"`

	PriceColor string `json:"priceColor,omitempty" ct:"color,maxlen=200,sec=style,label=价格颜色" l10n:"-"`

	CardBg string `json:"cardBg,omitempty" ct:"color,maxlen=200,sec=style,label=卡片底色" l10n:"-"`

	CardBorderColor string `json:"cardBorderColor,omitempty" ct:"color,maxlen=200,sec=style,label=卡片边框色" l10n:"-"`

	CardRadius string `json:"cardRadius,omitempty" ct:"dimension,maxlen=30,sec=style,label=卡片圆角" l10n:"-"`

	FeaturedBg string `json:"featuredBg,omitempty" ct:"color,maxlen=200,sec=style,label=主推卡底色" l10n:"-"`

	FeaturedText string `json:"featuredText,omitempty" ct:"color,maxlen=200,sec=style,label=主推卡文字色" l10n:"-"`

	Advanced core.AdvancedProps `json:"advanced" ct:"group"`
}

func (c *Component) Validate(node *core.Node, ids map[string]bool) (err error) {
	if err = core.ValidateNodeID(node.ID, node.Name, ids); err != nil {
		return err
	}
	if len(node.Children) > 0 {
		return fmt.Errorf("节点 %s: 价格切换为原子组件，不允许子节点", node.ID)
	}
	p, derr := core.DecodeProps[Props](node.Props)
	if derr != nil {
		return fmt.Errorf("节点 %s props 反序列化失败: %w", node.ID, derr)
	}
	if adv := core.AdvancedOf(&p); adv != nil {
		if err = core.ValidateAdvanced(adv, node.ID, ids); err != nil {
			return err
		}
	}
	if err = core.ValidateSpec(&p, node.ID); err != nil {
		return err
	}
	if p.Columns != 0 && (p.Columns < minCols || p.Columns > maxCols) {
		return fmt.Errorf("节点 %s: 桌面列数必须在 %d~%d 之间: %d", node.ID, minCols, maxCols, p.Columns)
	}
	if len(p.Plans) > 0 {
		if len(p.Plans) > maxPlans {
			return fmt.Errorf("节点 %s: 套餐最多 %d 档", node.ID, maxPlans)
		}
		for i, pl := range p.Plans {
			n := i + 1
			if strings.TrimSpace(pl.Name) == "" {
				return fmt.Errorf("节点 %s: 第 %d 档套餐缺少名称", node.ID, n)
			}
			if strings.TrimSpace(pl.MonthlyPrice) == "" || strings.TrimSpace(pl.YearlyPrice) == "" {
				return fmt.Errorf("%w: 节点 %s: 第 %d 档套餐需要月付与年付价格", core.ErrIncompleteNode, node.ID, n)
			}
			if strings.TrimSpace(pl.CtaUrl) != "" && !core.IsSafeURL(pl.CtaUrl) {
				return fmt.Errorf("节点 %s: 第 %d 档套餐按钮链接非法: %q", node.ID, n, pl.CtaUrl)
			}
			for _, f := range []struct {
				name string
				val  string
				max  int
			}{
				{"套餐名称", pl.Name, 60},
				{"套餐简介", pl.Desc, 120},
				{"月付价格", pl.MonthlyPrice, 20},
				{"年付价格", pl.YearlyPrice, 20},
				{"权益清单", pl.Features, 600},
				{"按钮文案", pl.CtaText, 40},
				{"套餐角标", pl.Badge, 20},
			} {
				if len([]rune(f.val)) > f.max {
					return fmt.Errorf("节点 %s: 第 %d 档%s过长（上限 %d 字符）", node.ID, n, f.name, f.max)
				}
			}
		}
		return nil
	}
	if strings.TrimSpace(p.MonthlyPrice) == "" || strings.TrimSpace(p.YearlyPrice) == "" {
		return fmt.Errorf("%w: 节点 %s: 价格切换需要月付与年付价格", core.ErrIncompleteNode, node.ID)
	}
	return nil
}

func colsOf(p *Props) int {
	if p.Columns >= minCols && p.Columns <= maxCols {
		return p.Columns
	}
	if len(p.Plans) > 0 && len(p.Plans) < defaultCols {
		return len(p.Plans)
	}
	return defaultCols
}

//go:embed pricingtoggle.css
var pricingtoggleCSS string

func compileCSS(id string, p *Props, b *core.CSSBuckets) {
	sel := "." + core.NodeClass(id)
	cols := colsOf(p)
	tabletCols := cols
	if tabletCols > 2 {
		tabletCols = 2
	}
	vars := map[string]string{
		"active":        orDefault(p.ActiveColor, "var(--sky-c-primary, #2563eb)"),
		"price_color":   orDefault(p.PriceColor, "var(--sky-c-text, #111827)"),
		"cols":          strconv.Itoa(cols),
		"cols_tablet":   strconv.Itoa(tabletCols),
		"card_bg":       orDefault(p.CardBg, "var(--sky-c-surface, #ffffff)"),
		"card_border":   orDefault(p.CardBorderColor, "var(--sky-c-border, #e5e7eb)"),
		"card_radius":   orDefault(p.CardRadius, "var(--sky-radius-xl, 16px)"),
		"featured_bg":   orDefault(p.FeaturedBg, "var(--sky-c-inverse-surface, #0f172a)"),
		"featured_text": orDefault(p.FeaturedText, "var(--sky-c-surface, #f8fafc)"),
	}
	if err := core.ApplyComponentCSSTmpl(b, sel, pricingtoggleCSS, vars); err != nil {
		core.ReportCSSCompileFailure("pricingtoggle", err)
	}
}

func orDefault(v, fallback string) string {
	if strings.TrimSpace(v) == "" {
		return fallback
	}
	return v
}

//go:embed pricingtoggle.html
var pricingtoggleTemplate string

//go:embed assets/enhance.js
var enhanceJS string
