// Package statcard 实现纯静态 KPI / 指标卡组件（含编译期纯 SVG 迷你趋势线）。
package statcard

import (
	_ "embed"
	"fmt"
	"strconv"
	"strings"

	"go_wp/pkg/builder/core"
)

const Type = "core.statcard"

const (
	VariantCard    = "card"
	VariantSoft    = "soft"
	VariantOutline = "outline"
	VariantPlain   = "plain"
)

const (
	DeltaUp   = "up"
	DeltaDown = "down"
	DeltaFlat = "flat"
)

const maxSparkPoints = 64

type Props struct {
	Label string `json:"label,omitempty" ct:"text,maxlen=100,sec=content,label=指标名称" l10n:"plain"`

	Value string `json:"value,omitempty" ct:"text,maxlen=60,sec=content,label=主数值" l10n:"-"`

	Prefix string `json:"prefix,omitempty" ct:"safe,maxlen=20,sec=content,label=前缀" l10n:"plain"`

	Suffix string `json:"suffix,omitempty" ct:"safe,maxlen=20,sec=content,label=后缀" l10n:"plain"`

	Delta string `json:"delta,omitempty" ct:"safe,maxlen=40,sec=content,label=变化量" l10n:"plain"`

	DeltaTone string `json:"deltaTone,omitempty" ct:"select,up=上升(正),down=下降(负),flat=持平,default=up,sec=content,label=趋势方向" l10n:"-"`

	HelpText string `json:"helpText,omitempty" ct:"text,maxlen=160,sec=content,label=补充说明" l10n:"plain"`

	Icon string `json:"icon,omitempty" ct:"icon,sec=content,label=图标" l10n:"-"`

	Sparkline string `json:"sparkline,omitempty" ct:"safe,maxlen=300,sec=content,label=迷你趋势数据(逗号分隔数字)" l10n:"-"`

	Variant string `json:"variant,omitempty" ct:"select,card=卡片,soft=浅底,outline=描边,plain=极简,default=card,sec=style,label=风格" l10n:"-"`

	Palette string `json:"palette,omitempty" ct:"select,=跟随主题主色,primary=主色,secondary=辅色,accent=强调色,success=成功,warning=警告,danger=危险,neutral=中性,sec=style,label=语义色板" l10n:"-"`

	AccentColor string `json:"accentColor,omitempty" ct:"color,maxlen=200,sec=style,label=主色覆盖" l10n:"-"`

	Align string `json:"align,omitempty" ct:"select,left=左对齐,center=居中,default=left,sec=style,label=对齐" l10n:"-"`

	Advanced core.AdvancedProps `json:"advanced" ct:"group"`
}

var Widget = core.Atom[Props]{
	Spec: core.AtomSpec[Props]{
		DisplayName:     "指标卡",
		ContentKeys:     []string{"label", "value", "delta", "helpText"},
		Hint:            "关键指标与迷你趋势线",
		PaletteCategory: core.PaletteCategoryBasic,
		DefaultProps: map[string]any{
			"label":     "月度活跃用户",
			"value":     "24,800",
			"delta":     "+12.4%",
			"deltaTone": DeltaUp,
			"helpText":  "较上月同期",
			"sparkline": "14,18,16,22,25,24,31",
			"variant":   VariantCard,
		},
		TypeName:      Type,
		Cacheable:     true,
		ValidateExtra: validateExtra,
	},
}

func validateExtra(p *Props, nodeID string) error {
	if strings.TrimSpace(p.Label) == "" && strings.TrimSpace(p.Value) == "" {
		return fmt.Errorf("%w: 指标卡必须提供指标名称或主数值", core.ErrIncompleteNode)
	}
	if err := core.ValidateColorPalette(p.Palette); err != nil {
		return err
	}
	switch strings.TrimSpace(p.DeltaTone) {
	case "", DeltaUp, DeltaDown, DeltaFlat:
	default:
		return fmt.Errorf("无效的趋势方向: %q", p.DeltaTone)
	}
	switch strings.TrimSpace(p.Variant) {
	case "", VariantCard, VariantSoft, VariantOutline, VariantPlain:
	default:
		return fmt.Errorf("无效的卡片风格: %q", p.Variant)
	}
	switch strings.TrimSpace(p.Align) {
	case "", "left", "center":
	default:
		return fmt.Errorf("无效的对齐方式: %q", p.Align)
	}
	if p.Icon != "" {
		if _, ok := core.IconSVG(p.Icon); !ok {
			return fmt.Errorf("未知图标: %q", p.Icon)
		}
	}
	if _, err := parseSparkline(p.Sparkline); err != nil {
		return err
	}
	return nil
}

func parseSparkline(raw string) ([]float64, error) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return nil, nil
	}
	parts := strings.Split(s, ",")
	if len(parts) < 2 {
		return nil, fmt.Errorf("迷你趋势数据至少需要 2 个逗号分隔数字")
	}
	if len(parts) > maxSparkPoints {
		return nil, fmt.Errorf("迷你趋势数据点数不能超过 %d", maxSparkPoints)
	}
	vals := make([]float64, 0, len(parts))
	for _, part := range parts {
		v, err := strconv.ParseFloat(strings.TrimSpace(part), 64)
		if err != nil {
			return nil, fmt.Errorf("迷你趋势数据包含非数字项: %q", part)
		}
		vals = append(vals, v)
	}
	return vals, nil
}

//go:embed statcard.css
var statcardCSS string

func effectiveVariant(v string) string {
	switch strings.TrimSpace(v) {
	case VariantSoft, VariantOutline, VariantPlain:
		return strings.TrimSpace(v)
	default:
		return VariantCard
	}
}

func compileCSS(id string, p *Props, b *core.CSSBuckets) {
	sel := "." + core.NodeClass(id)
	variant := effectiveVariant(p.Variant)
	accent := core.ResolvePaletteColor(p.Palette, p.AccentColor)
	align := "left"
	justify := "flex-start"
	if p.Align == "center" {
		align = "center"
		justify = "center"
	}
	vars := map[string]string{
		"accent":         accent,
		"align":          align,
		"justify":        justify,
		"variantCard":    core.BoolVar(variant == VariantCard),
		"variantSoft":    core.BoolVar(variant == VariantSoft),
		"variantOutline": core.BoolVar(variant == VariantOutline),
		"variantPlain":   core.BoolVar(variant == VariantPlain),
	}
	if err := core.ApplyComponentCSSTmpl(b, sel, statcardCSS, vars); err != nil {
		core.ReportCSSCompileFailure("statcard", err)
	}
}

func init() {
	core.Register(Widget, nodeViewOf, core.MotionParts{"label": "sky-stat-label", "value": "sky-stat-value", "badge": "sky-stat-delta"})
	core.RegisterTemplate("statcard", statcardTemplate)
}

//go:embed statcard.html
var statcardTemplate string
