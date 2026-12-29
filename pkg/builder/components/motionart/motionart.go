// Package motionart 实现灵动几何摆件组件：内置 10 种纯 CSS/SVG 几何动效与加载艺术变体（零 JS 运行时开销）。
package motionart

import (
	_ "embed"
	"fmt"
	"strings"

	"go_wp/pkg/builder/core"
)

const Type = "core.motionart"

func init() {
	core.Register(Widget, nodeViewOf, core.MotionParts{"caption": "sky-ma-caption"})
	core.RegisterTemplate("motionart", componentTemplate)
}

// Widget 是灵动几何摆件组件契约。
var Widget = core.Atom[Props]{
	Spec: core.AtomSpec[Props]{
		TypeName:        Type,
		DisplayName:     "灵动几何摆件",
		Hint:            "10 种纯 CSS 几何与加载动效艺术",
		PaletteCategory: core.PaletteCategoryMedia,
		PaletteIcon:     "component",
		PaletteKeywords: []string{"动效", "几何", "摆件", "无限", "牛顿摆", "轨道", "立方体", "沙漏", "日食", "骨牌", "硬币", "motion", "art", "loader"},
		DefaultProps: map[string]any{
			"variant":  "infinity",
			"size":     "md",
			"speed":    "normal",
			"caption":  "",
			"showCard": false,
		},
		ContentKeys:   []string{"caption"},
		Cacheable:     true,
		ValidateExtra: validateExtra,
	},
}

type Component struct{}

func (c *Component) Type() string   { return Type }
func (c *Component) PropsSpec() any { return &Props{} }
func (c *Component) Validate(node *core.Node, ids map[string]bool) error {
	return Widget.Validate(node, ids)
}
func (c *Component) Palette() core.PaletteMeta { return Widget.Palette() }

type Props struct {
	Variant     string             `json:"variant,omitempty" ct:"select,infinity=无限轨迹,newton=牛顿摆,orbit=三环轨道,cube=旋转立方体,hourglass=对称沙漏,eclipse=日蚀光晕,blocks=方块滑移,twinarcs=双弧对旋,domino=骨牌波浪,coin=双面旋转币,default=infinity,sec=content,label=动效变体" l10n:"-"`
	Size        string             `json:"size,omitempty" ct:"select,sm=精巧(64px),md=标准(96px),lg=展示(140px),default=md,sec=style,label=舞台尺寸" l10n:"-"`
	Speed       string             `json:"speed,omitempty" ct:"select,slow=舒缓(1.5x),normal=标准(1x),fast=轻快(0.7x),default=normal,sec=style,label=节律倍速" l10n:"-"`
	Caption     string             `json:"caption,omitempty" ct:"text,maxlen=80,sec=content,label=底部说明文案" l10n:"plain"`
	ShowCard    bool               `json:"showCard,omitempty" ct:"bool,sec=style,label=显示陈列底卡"`
	AccentColor string             `json:"accentColor,omitempty" ct:"color,maxlen=200,sec=style,label=主光效色" l10n:"-"`
	Advanced    core.AdvancedProps `json:"advanced" ct:"group"`
}

func normalizeVariant(v string) string {
	s := strings.TrimSpace(v)
	if s == "" {
		return "infinity"
	}
	return s
}

func validateExtra(p *Props, _ string) error {
	switch normalizeVariant(p.Variant) {
	case "infinity", "newton", "orbit", "cube", "hourglass", "eclipse", "blocks", "twinarcs", "domino", "coin":
	default:
		return fmt.Errorf("无效的动效变体: %q", p.Variant)
	}
	switch strings.TrimSpace(p.Size) {
	case "", "sm", "md", "lg":
	default:
		return fmt.Errorf("无效的舞台尺寸: %q", p.Size)
	}
	switch strings.TrimSpace(p.Speed) {
	case "", "slow", "normal", "fast":
	default:
		return fmt.Errorf("无效的节律倍速: %q", p.Speed)
	}
	return nil
}

//go:embed motionart.css
var componentCSS string

func CompileCSS(id string, p *Props, b *core.CSSBuckets) {
	compileCSS(id, p, b)
}

func compileCSS(id string, p *Props, b *core.CSSBuckets) {
	sel := "." + core.NodeClass(id)
	variant := normalizeVariant(p.Variant)
	sizePx := "96px"
	switch strings.TrimSpace(p.Size) {
	case "sm":
		sizePx = "64px"
	case "lg":
		sizePx = "140px"
	}
	durScale := "1"
	switch strings.TrimSpace(p.Speed) {
	case "slow":
		durScale = "1.5"
	case "fast":
		durScale = "0.7"
	}
	accent := strings.TrimSpace(p.AccentColor)
	if accent == "" {
		accent = "var(--sky-c-primary, #2563eb)"
	}

	vars := map[string]string{
		"size":         sizePx,
		"durScale":     durScale,
		"accent":       accent,
		"showCard":     core.BoolVar(p.ShowCard),
		"is_infinity":  core.BoolVar(variant == "infinity"),
		"is_newton":    core.BoolVar(variant == "newton"),
		"is_orbit":     core.BoolVar(variant == "orbit"),
		"is_cube":      core.BoolVar(variant == "cube"),
		"is_hourglass": core.BoolVar(variant == "hourglass"),
		"is_eclipse":   core.BoolVar(variant == "eclipse"),
		"is_blocks":    core.BoolVar(variant == "blocks"),
		"is_twinarcs":  core.BoolVar(variant == "twinarcs"),
		"is_domino":    core.BoolVar(variant == "domino"),
		"is_coin":      core.BoolVar(variant == "coin"),
	}
	if err := core.ApplyComponentCSSTmpl(b, sel, componentCSS, vars); err != nil {
		core.ReportCSSCompileFailure("motionart", err)
	}
}

//go:embed motionart.html
var componentTemplate string
