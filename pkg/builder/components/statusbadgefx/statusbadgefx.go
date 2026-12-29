// Package statusbadgefx 实现动态状态微件组件：涵盖双齿轮啮合、FaceID 扫脸、指纹扫描、电池充能、信号脉冲、连击火焰 6 种状态微件。
package statusbadgefx

import (
	_ "embed"
	"fmt"
	"strings"

	"go_wp/pkg/builder/core"
)

const Type = "core.statusbadgefx"

func init() {
	core.Register(Widget, nodeViewOf, core.MotionParts{"icon": "sky-sbx-icon", "label": "sky-sbx-label", "subtitle": "sky-sbx-sub"})
	core.RegisterTemplate("statusbadgefx", componentTemplate)
	core.RegisterEnhanceBlock(core.EnhanceBlock{
		Fns:           []string{"initStatusBadgeFx"},
		Feats:         []string{"data-statusbadgefx"},
		Source:        enhanceJS,
		DeferViewport: true,
	})
}

// Widget 是动态状态微件组件契约。
var Widget = core.Atom[Props]{
	Spec: core.AtomSpec[Props]{
		TypeName:        Type,
		DisplayName:     "动态状态微件",
		Hint:            "6 种齿轮/生物识别/充能状态动效",
		PaletteCategory: core.PaletteCategoryMarketing,
		PaletteIcon:     "component",
		PaletteKeywords: []string{"状态", "微件", "齿轮", "FaceID", "指纹", "电池", "信号", "连击", "status", "badge", "biometric"},
		DefaultProps: map[string]any{
			"variant":  "gears",
			"label":    "蓝牙耳机已配对",
			"subLabel": "点击切换工作状态",
			"active":   true,
		},
		ContentKeys:   []string{"label", "subLabel"},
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
	Variant     string             `json:"variant,omitempty" ct:"select,gears=双齿轮啮合,faceid=人脸识别,fingerprint=指纹解锁,battery=充能电池,signal=广播信号,streak=连击火焰,default=gears,sec=content,label=状态微件变体" l10n:"-"`
	Label       string             `json:"label,omitempty" ct:"text,maxlen=60,sec=content,label=主状态标题" l10n:"plain"`
	SubLabel    string             `json:"subLabel,omitempty" ct:"text,maxlen=80,sec=content,label=副状态说明" l10n:"plain"`
	Active      bool               `json:"active,omitempty" ct:"bool,sec=content,label=默认激活态"`
	AccentColor string             `json:"accentColor,omitempty" ct:"color,maxlen=200,sec=style,label=激活高亮色" l10n:"-"`
	Advanced    core.AdvancedProps `json:"advanced" ct:"group"`
}

func normalizeVariant(v string) string {
	s := strings.TrimSpace(v)
	if s == "" {
		return "gears"
	}
	return s
}

func validateExtra(p *Props, _ string) error {
	switch normalizeVariant(p.Variant) {
	case "gears", "faceid", "fingerprint", "battery", "signal", "streak":
	default:
		return fmt.Errorf("无效的状态微件变体: %q", p.Variant)
	}
	return nil
}

//go:embed statusbadgefx.css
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
		if variant == "streak" {
			accent = "var(--sky-c-warning, #f59e0b)"
		} else if variant == "battery" {
			accent = "var(--sky-c-success, #22c55e)"
		}
	}

	vars := map[string]string{
		"accent":         accent,
		"is_gears":       core.BoolVar(variant == "gears"),
		"is_faceid":      core.BoolVar(variant == "faceid"),
		"is_fingerprint": core.BoolVar(variant == "fingerprint"),
		"is_battery":     core.BoolVar(variant == "battery"),
		"is_signal":      core.BoolVar(variant == "signal"),
		"is_streak":      core.BoolVar(variant == "streak"),
	}
	if err := core.ApplyComponentCSSTmpl(b, sel, componentCSS, vars); err != nil {
		core.ReportCSSCompileFailure("statusbadgefx", err)
	}
}

//go:embed statusbadgefx.html
var componentTemplate string

//go:embed assets/enhance.js
var enhanceJS string
