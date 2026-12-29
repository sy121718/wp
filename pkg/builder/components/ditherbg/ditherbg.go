// Package ditherbg 实现像素氛围背景组件：内置 4 种预设动态意象（切面棱柱 / 等高线地形 / 悬浮区块 / 折纸飞翼），
// 支持 Dither 像素抖色与 ASCII 字符画两种风格预设切换，零外部依赖。
package ditherbg

import (
	_ "embed"
	"fmt"
	"strings"

	"go_wp/pkg/builder/core"
)

const Type = "core.ditherbg"

func init() {
	core.Register(Widget, nodeViewOf, core.MotionParts{"caption": "sky-dbg-caption"})
	core.RegisterTemplate("ditherbg", componentTemplate)
	core.RegisterEnhanceBlock(core.EnhanceBlock{
		Fns:           []string{"initDitherbg"},
		Feats:         []string{"data-ditherbg"},
		Source:        enhanceJS,
		DeferViewport: true,
	})
}

// Widget 是像素氛围背景组件契约（纯预设配置，不向编辑者暴露底层渲染参数）。
var Widget = core.Atom[Props]{
	Spec: core.AtomSpec[Props]{
		TypeName:        Type,
		DisplayName:     "像素氛围背景",
		Hint:            "5 种预设动态背景（Dither / ASCII 双风格）",
		PaletteCategory: core.PaletteCategoryMedia,
		PaletteIcon:     "component",
		PaletteKeywords: []string{"背景", "氛围", "像素", "抖色", "字符画", "棱柱", "等高线", "区块", "飞翼", "dither", "ascii", "canvas"},
		DefaultProps: map[string]any{
			"preset":     "orbit",
			"style":      "dither",
			"tone":       "auto",
			"density":    "balanced",
			"speed":      "calm",
			"minHeight":  "md",
			"showToggle": false,
			"caption":    "",
			"subline":    "",
		},
		ContentKeys:   []string{"caption", "subline"},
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
	Preset       string             `json:"preset,omitempty" ct:"select,orbit=回旋轨道,prism=切面棱柱,contour=等高线地形,blocks=悬浮区块,wings=折纸飞翼,stardust=漂浮星屑,default=orbit,sec=content,label=动效预设" l10n:"-"`
	Style        string             `json:"style,omitempty" ct:"select,dither=Dither 像素抖色,ascii=ASCII 字符画,default=dither,sec=content,label=渲染风格" l10n:"-"`
	Tone         string             `json:"tone,omitempty" ct:"select,auto=跟随主题,olive=橄榄灰绿,cobalt=静谧钴蓝,amber=暖砂琥珀,mono=极简炭灰,default=auto,sec=style,label=配色预设" l10n:"-"`
	Density      string             `json:"density,omitempty" ct:"select,fine=细腻,balanced=标准,bold=粗颗粒,default=balanced,sec=style,label=颗粒密度" l10n:"-"`
	Speed        string             `json:"speed,omitempty" ct:"select,calm=舒缓,normal=标准,still=静态定格,default=calm,sec=style,label=节奏预设" l10n:"-"`
	MinHeight    string             `json:"minHeight,omitempty" ct:"select,sm=紧凑(280px),md=标准(420px),lg=展示(560px),fill=铺满容器,default=md,sec=style,label=画布高度" l10n:"-"`
	ShowToggle   bool               `json:"showToggle,omitempty" ct:"bool,sec=content,label=显示风格切换按钮"`
	Caption      string             `json:"caption,omitempty" ct:"text,maxlen=80,sec=content,label=主标题文案(可选)" l10n:"plain"`
	Subline      string             `json:"subline,omitempty" ct:"text,maxlen=120,sec=content,label=副标题文案(可选)" l10n:"plain"`
	AmbientLayer bool               `json:"ambientLayer,omitempty" ct:"bool,sec=style,label=透明氛围背景层"`
	Advanced     core.AdvancedProps `json:"advanced" ct:"group"`
}

func pickOr(raw, fallback string) string {
	s := strings.TrimSpace(raw)
	if s == "" {
		return fallback
	}
	return s
}

func validateExtra(p *Props, _ string) error {
	switch pickOr(p.Preset, "orbit") {
	case "orbit", "prism", "contour", "blocks", "wings", "stardust":
	default:
		return fmt.Errorf("无效的动效预设: %q", p.Preset)
	}
	switch pickOr(p.Style, "dither") {
	case "dither", "ascii":
	default:
		return fmt.Errorf("无效的渲染风格: %q", p.Style)
	}
	switch pickOr(p.Tone, "auto") {
	case "auto", "olive", "cobalt", "amber", "mono":
	default:
		return fmt.Errorf("无效的配色预设: %q", p.Tone)
	}
	switch pickOr(p.Density, "balanced") {
	case "fine", "balanced", "bold":
	default:
		return fmt.Errorf("无效的颗粒密度: %q", p.Density)
	}
	switch pickOr(p.Speed, "calm") {
	case "calm", "normal", "still":
	default:
		return fmt.Errorf("无效的节奏预设: %q", p.Speed)
	}
	switch pickOr(p.MinHeight, "md") {
	case "sm", "md", "lg", "fill":
	default:
		return fmt.Errorf("无效的画布高度: %q", p.MinHeight)
	}
	return nil
}

//go:embed ditherbg.css
var componentCSS string

func CompileCSS(id string, p *Props, b *core.CSSBuckets) {
	compileCSS(id, p, b)
}

func compileCSS(id string, p *Props, b *core.CSSBuckets) {
	sel := "." + core.NodeClass(id)
	minH := "420px"
	heightVal := "auto"
	switch pickOr(p.MinHeight, "md") {
	case "sm":
		minH = "280px"
	case "lg":
		minH = "560px"
	case "fill":
		minH = "240px"
		heightVal = "100%"
	}
	bg := "var(--sky-c-bg-soft, #ecebe4)"
	ink := "var(--sky-c-text, #2a2e25)"
	switch pickOr(p.Tone, "auto") {
	case "olive":
		bg = "var(--sky-c-bg-soft, #ecebe4)"
		ink = "var(--sky-c-text, #33382e)"
	case "cobalt":
		bg = "var(--sky-c-bg-soft, #e9eef5)"
		ink = "var(--sky-c-text, #1d3557)"
	case "amber":
		bg = "var(--sky-c-bg-soft, #f3ece2)"
		ink = "var(--sky-c-text, #4a2e16)"
	case "mono":
		bg = "var(--sky-c-bg-soft, #efefef)"
		ink = "var(--sky-c-text, #19191b)"
	}

	vars := map[string]string{
		"minH":    minH,
		"height":  heightVal,
		"bg":      bg,
		"ink":     ink,
		"ambient": core.BoolVar(p.AmbientLayer),
	}
	if err := core.ApplyComponentCSSTmpl(b, sel, componentCSS, vars); err != nil {
		core.ReportCSSCompileFailure("ditherbg", err)
	}
}

//go:embed ditherbg.html
var componentTemplate string

//go:embed assets/enhance.js
var enhanceJS string
