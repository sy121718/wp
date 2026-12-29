package progress

import (
	_ "embed"
	"fmt"
	"strings"

	"go_wp/pkg/builder/core"
)

const Type = "core.progress"

const defaultMax = 100

type Props struct {
	Value int `json:"value,omitempty" ct:"int,min=0,max=100,sec=content,label=当前值"`

	Max int `json:"max,omitempty" ct:"int,min=1,max=100,sec=content,label=最大值"`

	Label string `json:"label,omitempty" ct:"text,maxlen=100,sec=content,label=标签" l10n:"text"`

	ShowPercent bool `json:"showPercent,omitempty" ct:"bool,sec=content,label=显示百分比"`

	Palette string `json:"palette,omitempty" ct:"select,=跟随主题主色,primary=主色,secondary=辅色,accent=强调色,success=成功,warning=警告,danger=危险,neutral=中性,sec=style,label=语义色板" l10n:"-"`

	Color string `json:"color,omitempty" ct:"color,maxlen=200,sec=style,label=颜色" l10n:"-"`

	TrackColor string `json:"trackColor,omitempty" ct:"color,maxlen=200,sec=style,label=轨道颜色" l10n:"-"`

	Height string `json:"height,omitempty" ct:"dimension,maxlen=20,sec=style,label=轨道高度" l10n:"-"`

	Radius string `json:"radius,omitempty" ct:"dimension,maxlen=20,sec=style,label=轨道圆角" l10n:"-"`

	LabelColor string `json:"labelColor,omitempty" ct:"color,maxlen=200,sec=style,label=标签颜色" l10n:"-"`

	Variant string `json:"variant,omitempty" ct:"select,bar=线性条,tide=潮汐液面,segments=十二段圆环,default=bar,sec=style,label=展示形态" l10n:"-"`

	Advanced core.AdvancedProps `json:"advanced" ct:"group"`
}

var Widget = core.Atom[Props]{
	Spec: core.AtomSpec[Props]{
		DisplayName:     "进度条",
		ContentKeys:     []string{"label"},
		Hint:            "数据进度",
		PaletteCategory: core.PaletteCategoryBasic,
		DefaultProps: map[string]any{
			"value": 60,
			"max":   100,
			"label": "完成度",
		},
		TypeName:      Type,
		ValidateExtra: validateExtra,
	},
}

func validateExtra(p *Props, nodeID string) (err error) {
	if err := core.ValidateColorPalette(p.Palette); err != nil {
		return err
	}
	if p.Max < 0 {
		return fmt.Errorf("进度上限不能为负: %d", p.Max)
	}
	if p.Value < 0 {
		return fmt.Errorf("进度值不能为负: %d", p.Value)
	}
	max := effectiveMax(p)
	if p.Value > max {
		return fmt.Errorf("进度值 %d 超过上限 %d", p.Value, max)
	}
	if p.Height != "" && !core.IsSafeCSSValue(p.Height) {
		return fmt.Errorf("无效的轨道高度: %q", p.Height)
	}
	if p.Radius != "" && !core.IsSafeCSSValue(p.Radius) {
		return fmt.Errorf("无效的轨道圆角: %q", p.Radius)
	}
	switch strings.TrimSpace(p.Variant) {
	case "", "bar", "tide", "segments":
	default:
		return fmt.Errorf("无效的进度条形态: %q", p.Variant)
	}
	return nil
}

func effectiveMax(p *Props) int {
	if p.Max <= 0 {
		return defaultMax
	}
	return p.Max
}

func percent(p *Props) int {
	max := effectiveMax(p)
	v := p.Value
	if v < 0 {
		v = 0
	}
	if v > max {
		v = max
	}
	if max <= 0 {
		return 0
	}
	return v * 100 / max
}

//go:embed progress.css
var progressCSS string

func orDefault(v, fallback string) string {
	if strings.TrimSpace(v) == "" {
		return fallback
	}
	return v
}

func compileCSS(id string, p *Props, b *core.CSSBuckets) {
	sel := "." + core.NodeClass(id)
	color := core.ResolvePaletteColor(p.Palette, p.Color)
	variant := strings.TrimSpace(p.Variant)
	vars := map[string]string{
		"width":        fmt.Sprintf("%d%%", percent(p)),
		"color":        color,
		"track":        orDefault(p.TrackColor, "var(--sky-c-surface-alt, rgba(0,0,0,0.05))"),
		"height":       orDefault(p.Height, "8px"),
		"radius":       orDefault(p.Radius, "var(--sky-radius-pill, 9999px)"),
		"label_color":  orDefault(p.LabelColor, "var(--sky-c-text-mute, #6b7280)"),
		"show_percent": core.BoolVar(p.ShowPercent),
		"is_tide":      core.BoolVar(variant == "tide"),
		"is_segments":  core.BoolVar(variant == "segments"),
	}
	if err := core.ApplyComponentCSSTmpl(b, sel, progressCSS, vars); err != nil {

		core.ReportCSSCompileFailure("progress", err)
	}
}

func init() {
	core.Register(Widget, nodeViewOf, core.MotionParts{"label": "sky-progress-label"})
	core.RegisterTemplate("progress", progressTemplate)
}

//go:embed progress.html
var progressTemplate string
