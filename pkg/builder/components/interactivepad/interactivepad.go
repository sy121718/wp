// Package interactivepad 实现物理互动画板组件：包含磁吸点阵、按压涟漪、弹性弦线、磁吸九宫格、扫秒时钟、黑胶搓盘、三维波面 7 种微互动装置。
package interactivepad

import (
	_ "embed"
	"fmt"
	"strings"

	"go_wp/pkg/builder/core"
)

const Type = "core.interactivepad"

func init() {
	core.Register(Widget, nodeViewOf, core.MotionParts{"title": "sky-ip-title", "caption": "sky-ip-hint"})
	core.RegisterTemplate("interactivepad", componentTemplate)
	core.RegisterEnhanceBlock(core.EnhanceBlock{
		Fns:           []string{"initWaveglass"},
		Feats:         []string{"data-ip-waveglass"},
		Source:        waveglassJS,
		DeferViewport: true,
	})
	core.RegisterEnhanceBlock(core.EnhanceBlock{
		Fns:           []string{"initInteractivePad"},
		Feats:         []string{"data-interactivepad"},
		Source:        enhanceJS,
		DeferViewport: true,
	})
}

// Widget 是物理互动画板组件契约。
var Widget = core.Atom[Props]{
	Spec: core.AtomSpec[Props]{
		TypeName:        Type,
		DisplayName:     "物理互动画板",
		Hint:            "7 种指针与触控物理微互动装置",
		PaletteCategory: core.PaletteCategoryMarketing,
		PaletteIcon:     "component",
		PaletteKeywords: []string{"物理", "互动", "磁吸", "涟漪", "琴弦", "时钟", "黑胶", "波面", "WebGL", "3D", "interactive", "physics", "vinyl"},
		DefaultProps: map[string]any{
			"variant": "magnet",
			"title":   "物理微互动实验台",
			"hint":    "移动鼠标或点击触碰画板体验反馈",
		},
		ContentKeys:   []string{"title", "hint"},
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
	Variant     string             `json:"variant,omitempty" ct:"select,magnet=磁吸点阵,ripple=指尖涟漪,string=拨动琴弦,snapgrid=磁吸九宫格,clock=扫秒机械表,vinyl=黑胶搓盘,waveglass=三维弹性波面,default=magnet,sec=content,label=互动装置变体" l10n:"-"`
	Title       string             `json:"title,omitempty" ct:"text,maxlen=80,sec=content,label=顶部标题" l10n:"plain"`
	Hint        string             `json:"hint,omitempty" ct:"text,maxlen=100,sec=content,label=操作提示语" l10n:"plain"`
	AccentColor string             `json:"accentColor,omitempty" ct:"color,maxlen=200,sec=style,label=主高亮色" l10n:"-"`
	Advanced    core.AdvancedProps `json:"advanced" ct:"group"`
}

func normalizeVariant(v string) string {
	s := strings.TrimSpace(v)
	if s == "" {
		return "magnet"
	}
	return s
}

func validateExtra(p *Props, _ string) error {
	switch normalizeVariant(p.Variant) {
	case "magnet", "ripple", "string", "snapgrid", "clock", "vinyl", "waveglass":
	default:
		return fmt.Errorf("无效的互动画板变体: %q", p.Variant)
	}
	return nil
}

//go:embed interactivepad.css
var componentCSS string

func CompileCSS(id string, p *Props, b *core.CSSBuckets) {
	compileCSS(id, p, b)
}

func compileCSS(id string, p *Props, b *core.CSSBuckets) {
	sel := "." + core.NodeClass(id)
	variant := normalizeVariant(p.Variant)
	accent := strings.TrimSpace(p.AccentColor)
	if accent == "" {
		accent = "var(--sky-c-primary, #2563eb)"
	}

	vars := map[string]string{
		"accent":       accent,
		"is_waveglass": core.BoolVar(variant == "waveglass"),
		"is_magnet":    core.BoolVar(variant == "magnet"),
		"is_ripple":    core.BoolVar(variant == "ripple"),
		"is_string":    core.BoolVar(variant == "string"),
		"is_snapgrid":  core.BoolVar(variant == "snapgrid"),
		"is_clock":     core.BoolVar(variant == "clock"),
		"is_vinyl":     core.BoolVar(variant == "vinyl"),
	}
	if err := core.ApplyComponentCSSTmpl(b, sel, componentCSS, vars); err != nil {
		core.ReportCSSCompileFailure("interactivepad", err)
	}
}

//go:embed interactivepad.html
var componentTemplate string

//go:embed assets/enhance.js
var enhanceJS string

//go:embed assets/enhance-waveglass.js
var waveglassJS string
