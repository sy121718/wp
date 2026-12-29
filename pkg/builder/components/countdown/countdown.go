package countdown

import (
	_ "embed"
	"fmt"
	"strings"
	"time"

	"go_wp/pkg/builder/core"
)

//go:embed assets/enhance.js
var enhanceJS string

const Type = "core.countdown"

// 作者手写目标时间的常见变体都收：带秒的排在只有分钟的之前，
// 否则 "2006-01-02 15:04" 会把带秒的值截断后当成合法值。
var targetDateLayouts = []string{
	time.RFC3339,
	"2006-01-02T15:04:05",
	"2006-01-02T15:04",
	"2006-01-02 15:04:05",
	"2006-01-02 15:04",
	"2006-01-02",
}

type Props struct {
	TargetDate string `json:"targetDate,omitempty" ct:"datetime,sec=content,label=目标时间" l10n:"-"`

	ShowDays bool `json:"showDays,omitempty" ct:"bool,sec=content,label=显示天数"`

	ExpiredText string `json:"expiredText,omitempty" ct:"text,maxlen=80,sec=content,label=到期后提示文案" l10n:"text"`

	UnitStyle string `json:"unitStyle,omitempty" ct:"select,=跟随站点语言,short-en=英文简写(D/H/M/S),en=英文全称(Days/Hrs/Min/Sec),zh=中文(天/时/分/秒),sec=content,label=单位显示风格" l10n:"-"`

	NumberSize string `json:"numberSize,omitempty" ct:"dimension,maxlen=20,sec=style,label=数字字号" l10n:"-"`

	NumberColor string `json:"numberColor,omitempty" ct:"color,maxlen=200,sec=style,label=数字颜色" l10n:"-"`

	NumberBg string `json:"numberBg,omitempty" ct:"color,maxlen=200,sec=style,label=数字底色" l10n:"-"`

	BoxRadius string `json:"boxRadius,omitempty" ct:"dimension,maxlen=20,sec=style,label=方框圆角" l10n:"-"`

	LabelColor string `json:"labelColor,omitempty" ct:"color,maxlen=200,sec=style,label=单位文字色" l10n:"-"`

	FlipCard bool `json:"flipCard,omitempty" ct:"bool,sec=style,label=3D 翻页卡片动效"`

	Advanced core.AdvancedProps `json:"advanced" ct:"group"`
}

var Widget = core.Atom[Props]{
	Spec: core.AtomSpec[Props]{
		DisplayName:     "倒计时",
		Hint:            "营销倒计时",
		PaletteCategory: core.PaletteCategoryBasic,
		DefaultProps: map[string]any{
			"targetDate": "2030-01-01 00:00:00",
			"showDays":   true,
		},
		TypeName:      Type,
		ValidateExtra: validateExtra,
	},
}

func validateExtra(p *Props, nodeID string) (err error) {
	if p.TargetDate == "" {
		return fmt.Errorf("必须提供目标时间")
	}
	if _, ok := parseTargetDate(p.TargetDate); !ok {
		return fmt.Errorf("无效的目标时间: %q（支持 RFC3339 或 2006-01-02 15:04:05）", p.TargetDate)
	}
	switch p.UnitStyle {
	case "", "short-en", "en", "zh":
	default:
		return fmt.Errorf("无效的单位显示风格: %q", p.UnitStyle)
	}
	if p.NumberSize != "" && !core.IsSafeCSSValue(p.NumberSize) {
		return fmt.Errorf("无效的数字字号: %q", p.NumberSize)
	}
	if p.BoxRadius != "" && !core.IsSafeCSSValue(p.BoxRadius) {
		return fmt.Errorf("无效的方框圆角: %q", p.BoxRadius)
	}
	return nil
}

// parseTargetDate 解析作者填的目标时间。
//
// 先 TrimSpace：检查器里多打一个尾空格曾让整页预览 422 ——
// 报错里 %q 保留引号就是为了让那个空格看得见，所以这里只做归一不做丢弃。
// 无时区的写法按 UTC 解释（time.Parse 的默认行为），BuildView 再统一 .UTC()：
// 同一份文档换机器渲染结果不变。改成 time.Local 会平移所有存量倒计时的触发时刻。
func parseTargetDate(s string) (time.Time, bool) {
	s = strings.TrimSpace(s)
	if s == "" {
		return time.Time{}, false
	}
	for _, layout := range targetDateLayouts {
		if t, err := time.Parse(layout, s); err == nil {
			return t, true
		}
	}
	return time.Time{}, false
}

//go:embed countdown.css
var countdownCSS string

func orDefault(v, fallback string) string {
	if strings.TrimSpace(v) == "" {
		return fallback
	}
	return v
}

func compileCSS(id string, p *Props, b *core.CSSBuckets) {
	sel := "." + core.NodeClass(id)
	vars := map[string]string{
		"num_size":    orDefault(p.NumberSize, "2rem"),
		"num_color":   orDefault(p.NumberColor, "var(--sky-c-text, #111827)"),
		"num_bg":      orDefault(p.NumberBg, "rgba(0,0,0,0.05)"),
		"box_radius":  orDefault(p.BoxRadius, "var(--sky-radius-md, 6px)"),
		"label":       orDefault(p.LabelColor, "var(--sky-c-text-mute, #6b7280)"),
		"has_expired": core.BoolVar(strings.TrimSpace(p.ExpiredText) != ""),
		"flip_card":   core.BoolVar(p.FlipCard),
	}
	if err := core.ApplyComponentCSSTmpl(b, sel, countdownCSS, vars); err != nil {
		core.ReportCSSCompileFailure("countdown", err)
	}
}

func init() {
	core.Register(Widget, nodeViewOf, core.MotionParts{"value": "cd-num", "label": "cd-label"})
	core.RegisterTemplate("countdown", countdownTemplate)
	core.RegisterEnhanceBlock(core.EnhanceBlock{
		Fns:           []string{"initCountdowns"},
		Feats:         []string{"data-countdown"},
		Source:        enhanceJS,
		DeferViewport: true,
	})
}

//go:embed countdown.html
var countdownTemplate string
