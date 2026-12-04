package productsummary

import (
	_ "embed"
	"fmt"
	"strings"

	"go_wp/pkg/builder/core"
)

const Type = "core.productSummary"

const (
	ModeStatic  = "static"
	ModeCurrent = "current"
)

type GuaranteeItem struct {
	ID string `json:"id,omitempty" l10n:"-"`

	Icon  string `json:"icon,omitempty" l10n:"-"`
	Label string `json:"label,omitempty" l10n:"-"`
}

type Props struct {
	DataMode string `json:"dataMode,omitempty" ct:"select,static=示例/静态,current=当前商品/档案页,default=static,sec=content,label=数据来源" l10n:"-"`
	TitleTag string `json:"titleTag,omitempty" ct:"select,h1=H1,h2=H2,h3=H3,default=h1,sec=content,label=标题标签" l10n:"-"`
	Currency string `json:"currency,omitempty" ct:"string,maxlen=8,sec=content,label=货币符号" l10n:"-"`

	ShowCategory   bool `json:"showCategory,omitempty" ct:"bool,default=true,sec=content,label=显示分类链接"`
	ShowBrand      bool `json:"showBrand,omitempty" ct:"bool,default=true,sec=content,label=显示品牌徽标"`
	ShowRating     bool `json:"showRating,omitempty" ct:"bool,default=true,sec=content,label=显示评分概览"`
	ShowSKU        bool `json:"showSku,omitempty" ct:"bool,default=true,sec=content,label=显示SKU编码"`
	ShowExcerpt    bool `json:"showExcerpt,omitempty" ct:"bool,default=true,sec=content,label=显示商品简述"`
	ShowShare      bool `json:"showShare,omitempty" ct:"bool,default=true,sec=content,label=显示分享按钮"`
	ShowGuarantees bool `json:"showGuarantees,omitempty" ct:"bool,default=true,sec=content,label=显示信任保障栏"`

	DemoCategory     string `json:"demoCategory,omitempty" ct:"string,maxlen=40,showif=dataMode:static,sec=content,label=示例分类" l10n:"plain,maxRunes=40"`
	DemoBrand        string `json:"demoBrand,omitempty" ct:"string,maxlen=40,showif=dataMode:static,sec=content,label=示例品牌" l10n:"plain"`
	DemoTitle        string `json:"demoTitle,omitempty" ct:"string,maxlen=120,showif=dataMode:static,sec=content,label=示例标题" l10n:"plain"`
	DemoSubtitle     string `json:"demoSubtitle,omitempty" ct:"string,maxlen=160,showif=dataMode:static,sec=content,label=示例副标题" l10n:"plain,maxRunes=160"`
	DemoPrice        string `json:"demoPrice,omitempty" ct:"string,maxlen=24,showif=dataMode:static,sec=content,label=示例售价" l10n:"-"`
	DemoComparePrice string `json:"demoComparePrice,omitempty" ct:"string,maxlen=24,showif=dataMode:static,sec=content,label=示例划线价" l10n:"-"`
	DemoRating       string `json:"demoRating,omitempty" ct:"string,maxlen=12,showif=dataMode:static,sec=content,label=示例评分" l10n:"-"`
	DemoReviewCount  string `json:"demoReviewCount,omitempty" ct:"string,maxlen=12,showif=dataMode:static,sec=content,label=示例评价数" l10n:"-"`
	DemoSKU          string `json:"demoSku,omitempty" ct:"string,maxlen=40,showif=dataMode:static,sec=content,label=示例SKU" l10n:"-"`
	DemoExcerpt      string `json:"demoExcerpt,omitempty" ct:"textarea,maxlen=400,showif=dataMode:static,sec=content,label=示例简述" l10n:"text"`

	Guarantees []GuaranteeItem `json:"guarantees,omitempty"`

	Align        string             `json:"align,omitempty" ct:"select,left=左对齐,center=居中对齐,default=left,sec=style,label=内容对齐" l10n:"-"`
	TitleColor   string             `json:"titleColor,omitempty" ct:"color,maxlen=200,sec=style,label=标题颜色" l10n:"-"`
	PriceColor   string             `json:"priceColor,omitempty" ct:"color,maxlen=200,sec=style,label=售价颜色" l10n:"-"`
	CompareColor string             `json:"compareColor,omitempty" ct:"color,maxlen=200,sec=style,label=划线价颜色" l10n:"-"`
	BadgeBg      string             `json:"badgeBg,omitempty" ct:"color,maxlen=200,sec=style,label=折扣标签底色" l10n:"-"`
	Advanced     core.AdvancedProps `json:"advanced" ct:"group"`
}

type Component struct {
	core.Atom[Props]
}

func (c *Component) AlignedRepeater() core.AlignedRepeaterSpec {
	return core.AlignedRepeaterSpec{
		AlignKey: "guarantees",
		Field:    "label",
		Noun:     "保障项",
		Label:    "保障文案",
		AddText:  "+ 添加保障承诺",
		Plain:    true,
		Extra: []core.RepeaterExtra{
			{Key: "icon", Label: "图标", Kind: "icon"},
		},
	}
}

var Widget = &Component{Atom: core.Atom[Props]{
	Spec: core.AtomSpec[Props]{
		TypeName:        Type,
		PaletteCategory: core.PaletteCategoryBasic,
		DisplayName:     "商品摘要区",
		Hint:            "展示品牌分类、标题、价格折扣、评分、SKU、简述与信任保障（可联动规格切换）",
		ValidateExtra:   validateExtra,
		DefaultProps: map[string]any{
			"dataMode":         ModeStatic,
			"titleTag":         "h1",
			"currency":         "¥",
			"showCategory":     true,
			"showBrand":        true,
			"showRating":       true,
			"showSku":          true,
			"showExcerpt":      true,
			"showShare":        true,
			"showGuarantees":   true,
			"demoCategory":     "精选音频",
			"demoBrand":        "SONIC STUDIO",
			"demoTitle":        "Studio Pro 无线主动降噪头戴耳机",
			"demoSubtitle":     "40mm 定制动圈单元 · 48 小时续航 · 多设备无缝切换",
			"demoPrice":        "1299.00",
			"demoComparePrice": "1599.00",
			"demoRating":       "4.9",
			"demoReviewCount":  "128",
			"demoSku":          "SN-PRO-001",
			"demoExcerpt":      "采用轻量化记忆海绵耳罩与混合数字降噪技术，兼顾工作室监听解析度与全天候佩戴舒适度。",
			"guarantees": []any{
				map[string]any{"icon": "truck", "label": "顺丰包邮 48 小时发货"},
				map[string]any{"icon": "shield", "label": "7 天无理由退换 · 2 年质保"},
				map[string]any{"icon": "check", "label": "品牌官方正品直供"},
			},
		},
	},
}}

func validateExtra(p *Props, _ string) error {
	switch effectiveMode(p) {
	case ModeStatic, ModeCurrent:
	default:
		return fmt.Errorf("无效的数据来源 %q", p.DataMode)
	}
	switch effectiveTitleTag(p) {
	case "h1", "h2", "h3":
	default:
		return fmt.Errorf("无效的标题标签 %q", p.TitleTag)
	}
	return nil
}

func effectiveMode(p *Props) string {
	if p == nil || strings.TrimSpace(p.DataMode) == "" {
		return ModeStatic
	}
	return strings.TrimSpace(p.DataMode)
}

func effectiveTitleTag(p *Props) string {
	if p == nil || strings.TrimSpace(p.TitleTag) == "" {
		return "h1"
	}
	return strings.TrimSpace(p.TitleTag)
}

func effectiveCurrency(p *Props) string {
	if p == nil || strings.TrimSpace(p.Currency) == "" {
		return "¥"
	}
	return strings.TrimSpace(p.Currency)
}

//go:embed productsummary.css
var summaryCSS string

func CompileCSS(id string, p *Props, b *core.CSSBuckets) {
	sel := "." + core.NodeClass(id)
	titleColor := "var(--sky-c-text, #111827)"
	priceColor := "var(--sky-c-primary, #2563eb)"
	compareColor := "var(--sky-c-text-mute, #6b7280)"
	badgeBg := "var(--sky-c-danger, #dc2626)"
	align := "left"
	if p != nil {
		if v := strings.TrimSpace(p.TitleColor); v != "" {
			titleColor = v
		}
		if v := strings.TrimSpace(p.PriceColor); v != "" {
			priceColor = v
		}
		if v := strings.TrimSpace(p.CompareColor); v != "" {
			compareColor = v
		}
		if v := strings.TrimSpace(p.BadgeBg); v != "" {
			badgeBg = v
		}
		if p.Align == "center" {
			align = "center"
		}
	}
	vars := map[string]string{
		"titleColor":   titleColor,
		"priceColor":   priceColor,
		"compareColor": compareColor,
		"badgeBg":      badgeBg,
		"align":        align,
		"isCenter":     core.BoolVar(align == "center"),
	}
	if err := core.ApplyComponentCSSTmpl(b, sel, summaryCSS, vars); err != nil {
		panic(fmt.Sprintf("productsummary 组件样式解析失败: %v", err))
	}
}

//go:embed product_summary.jet
var summaryTemplate string

//go:embed assets/enhance.js
var enhanceJS string

func init() {
	core.Register(Widget, nodeViewOf)
	core.RegisterTemplate("product_summary", summaryTemplate)
	core.RegisterEnhanceBlock(core.EnhanceBlock{
		Fns:    []string{"initProductSummaries"},
		Feats:  []string{"data-product-summary"},
		Source: enhanceJS,
	})
}
