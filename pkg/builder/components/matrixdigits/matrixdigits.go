// Package matrixdigits 实现 5×7 LED 点阵数字屏组件：支持多读数轮播切换与按列错峰刷新。
package matrixdigits

import (
	_ "embed"
	"fmt"
	"strings"

	"go_wp/pkg/builder/core"
)

const Type = "core.matrixdigits"

const maxReadings = 8

func init() {
	core.Register(Widget, nodeViewOf, core.MotionParts{"caption": "sky-md-caption"})
	core.RegisterTemplate("matrixdigits", componentTemplate)
	core.RegisterEnhanceBlock(core.EnhanceBlock{
		Fns:           []string{"initMatrixDigits"},
		Feats:         []string{"data-matrixdigits"},
		Source:        enhanceJS,
		DeferViewport: true,
	})
}

// Widget 是点阵数字屏组件契约。
var Widget = core.Atom[Props]{
	Spec: core.AtomSpec[Props]{
		TypeName:        Type,
		DisplayName:     "点阵数字屏",
		Hint:            "5×7 LED 点阵读数切换",
		PaletteCategory: core.PaletteCategoryTypography,
		PaletteIcon:     "component",
		PaletteKeywords: []string{"点阵", "LED", "数字", "仪表", "matrix", "digits"},
		DefaultProps: map[string]any{
			"readings":   "99.9%\n18MS\n60FPS",
			"caption":    "实时边缘节点指标",
			"intervalMs": 2800,
			"autoPlay":   true,
			"dotSize":    "md",
		},
		ContentKeys:   []string{"readings", "caption"},
		Cacheable:     true,
		ValidateExtra: validateExtra,
	},
}

type Component struct{}

func (c *Component) Type() string   { return Type }
func (c *Component) PropsSpec() any { return &Props{} }
func (c *Component) Validate(n *core.Node, ids map[string]bool) error {
	return Widget.Validate(n, ids)
}
func (c *Component) Palette() core.PaletteMeta { return Widget.Palette() }

type Props struct {
	Readings string `json:"readings,omitempty" ct:"textarea,maxlen=240,sec=content,label=点阵读数(每行一条，支持数字/字母/:.%+-)" l10n:"-"`

	Source string `json:"source,omitempty" ct:"select,=自定义读数,readings=自定义读数,clock=实时电子钟,default=,sec=content,label=数据来源" l10n:"-"`

	Timezone string `json:"timezone,omitempty" ct:"text,maxlen=60,sec=content,label=时区(IANA),placeholder=如 Asia/Shanghai（留空用访客本地）,showif=source:clock" l10n:"-"`

	ClockFormat string `json:"clockFormat,omitempty" ct:"select,=时:分:秒(24h),hhmm=时:分(24h),default=,sec=content,label=时间格式,showif=source:clock" l10n:"-"`

	Caption string `json:"caption,omitempty" ct:"text,maxlen=80,sec=content,label=底部说明" l10n:"plain"`

	IntervalMs int `json:"intervalMs,omitempty" ct:"int,min=1000,max=15000,sec=content,label=自动切换间隔(ms)"`

	AutoPlay bool `json:"autoPlay,omitempty" ct:"bool,sec=content,label=多读数自动轮播"`

	DotColor string `json:"dotColor,omitempty" ct:"color,maxlen=200,sec=style,label=点亮点颜色" l10n:"-"`

	PanelBg string `json:"panelBg,omitempty" ct:"color,maxlen=200,sec=style,label=面板底色" l10n:"-"`

	DotSize string `json:"dotSize,omitempty" ct:"select,sm=紧凑(5px),md=标准(7px),lg=醒目(9px),default=md,sec=style,label=点阵颗粒,showif=displayMode:led" l10n:"-"`

	DisplayMode string `json:"displayMode,omitempty" ct:"select,led=LED 点阵屏,splitflap=机械翻牌板,default=led,sec=style,label=显示风格" l10n:"-"`

	Advanced core.AdvancedProps `json:"advanced" ct:"group"`
}

func parseReadings(raw string) []string {
	lines := strings.Split(strings.ReplaceAll(raw, "\r\n", "\n"), "\n")
	out := make([]string, 0, len(lines))
	for _, line := range lines {
		s := strings.ToUpper(strings.TrimSpace(line))
		if s != "" {
			out = append(out, s)
		}
	}
	return out
}

func validateExtra(p *Props, nodeID string) error {
	src := strings.TrimSpace(p.Source)
	switch src {
	case "", "readings", "clock":
	default:
		return fmt.Errorf("无效的数据来源: %q", p.Source)
	}
	if src == "clock" {
		if tz := strings.TrimSpace(p.Timezone); tz != "" {
			for _, r := range tz {
				if !(r >= 'A' && r <= 'Z' || r >= 'a' && r <= 'z' || r >= '0' && r <= '9' || r == '_' || r == '/' || r == '+' || r == '-' || r == '.') {
					return fmt.Errorf("无效的时区标识: %q", p.Timezone)
				}
			}
		}
		switch strings.TrimSpace(p.ClockFormat) {
		case "", "hhmm":
		default:
			return fmt.Errorf("无效的时间格式: %q", p.ClockFormat)
		}
	} else {
		readings := parseReadings(p.Readings)
		if len(readings) == 0 {
			return fmt.Errorf("%w: 点阵数字屏至少需要 1 条读数", core.ErrIncompleteNode)
		}
		if len(readings) > maxReadings {
			return fmt.Errorf("点阵数字屏最多 %d 条读数", maxReadings)
		}
		for i, r := range readings {
			if len([]rune(r)) > 10 {
				return fmt.Errorf("第 %d 条读数 %q 超过 10 个字符上限", i+1, r)
			}
		}
	}
	switch strings.TrimSpace(p.DotSize) {
	case "", "sm", "md", "lg":
	default:
		return fmt.Errorf("无效的点阵颗粒规格: %q", p.DotSize)
	}
	switch strings.TrimSpace(p.DisplayMode) {
	case "", "led", "splitflap":
	default:
		return fmt.Errorf("无效的显示风格: %q", p.DisplayMode)
	}
	return nil
}

//go:embed matrixdigits.css
var componentCSS string

func CompileCSS(id string, p *Props, b *core.CSSBuckets) {
	compileCSS(id, p, b)
}

func compileCSS(id string, p *Props, b *core.CSSBuckets) {
	sel := "." + core.NodeClass(id)
	dotPx, gapPx := "7px", "2px"
	switch strings.TrimSpace(p.DotSize) {
	case "sm":
		dotPx, gapPx = "5px", "1.5px"
	case "lg":
		dotPx, gapPx = "9px", "2.5px"
	}
	dotColor := strings.TrimSpace(p.DotColor)
	if dotColor == "" {
		dotColor = "var(--sky-c-success, #22c55e)"
	}
	panelBg := strings.TrimSpace(p.PanelBg)
	if panelBg == "" {
		panelBg = "var(--sky-c-heading, #0f172a)"
	}

	isSplitFlap := strings.TrimSpace(p.DisplayMode) == "splitflap"
	vars := map[string]string{
		"dotPx":       dotPx,
		"gapPx":       gapPx,
		"dotColor":    dotColor,
		"panelBg":     panelBg,
		"isLED":       core.BoolVar(!isSplitFlap),
		"isSplitFlap": core.BoolVar(isSplitFlap),
	}
	if err := core.ApplyComponentCSSTmpl(b, sel, componentCSS, vars); err != nil {
		core.ReportCSSCompileFailure("matrixdigits", err)
	}
}

//go:embed matrixdigits.html
var componentTemplate string

//go:embed assets/enhance.js
var enhanceJS string
