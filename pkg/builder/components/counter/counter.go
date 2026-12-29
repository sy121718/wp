package counter

import (
	_ "embed"
	"fmt"
	"math"
	"strconv"
	"strings"

	"go_wp/pkg/builder/core"
)

const Type = "core.counter"

//go:embed assets/enhance.js
var enhanceJS string

func init() {
	core.Register(&Component{}, nodeViewOf, core.MotionParts{"value": "sky-counter-value"})
	core.RegisterTemplate("counter", counterTemplate)

	core.RegisterEnhanceBlock(core.EnhanceBlock{
		Fns:           []string{"initCounters"},
		Feats:         []string{"data-counter"},
		Source:        enhanceJS,
		DeferViewport: true,
	})
}

type Component struct{}

func (c *Component) Type() string { return Type }

func (c *Component) PropsSpec() any { return &Props{} }

func (c *Component) Palette() core.PaletteMeta {
	return core.PaletteMeta{
		Type:     Type,
		Category: core.PaletteCategoryBasic,
		DefaultProps: map[string]any{
			"start":  0,
			"end":    100,
			"suffix": "+",
		},
		DisplayName: "计数器",
		Hint:        "数字统计",
	}
}

type Props struct {
	Start float64 `json:"start,omitempty" ct:"number,sec=content,label=起始值"`

	End float64 `json:"end,omitempty" ct:"number,sec=content,label=结束值"`

	Decimals int `json:"decimals,omitempty" ct:"int,min=0,max=6,sec=content,label=小数位"`

	ThousandsSep bool `json:"thousandsSep,omitempty" ct:"bool,sec=content,label=千分位逗号分隔"`

	Prefix string `json:"prefix,omitempty" ct:"text,maxlen=20,sec=content,label=前缀" l10n:"plain"`

	Suffix string `json:"suffix,omitempty" ct:"text,maxlen=20,sec=content,label=后缀" l10n:"plain"`

	Label string `json:"label,omitempty" ct:"text,maxlen=100,sec=content,label=标签" l10n:"plain"`

	Sublabel string `json:"sublabel,omitempty" ct:"text,maxlen=120,sec=content,label=副标题说明" l10n:"plain"`

	Duration float64 `json:"duration,omitempty" ct:"number,sec=content,label=动画时长(s)"`

	Odometer bool `json:"odometer,omitempty" ct:"bool,sec=style,label=滚轮里程表动效"`

	Color string `json:"color,omitempty" ct:"color,maxlen=200,sec=style,label=数字颜色" l10n:"-"`

	LabelColor string `json:"labelColor,omitempty" ct:"color,maxlen=200,sec=style,label=标签颜色" l10n:"-"`

	FontSize string `json:"fontSize,omitempty" ct:"dimension,maxlen=30,sec=style,label=字号" l10n:"-"`

	Align string `json:"align,omitempty" ct:"select,left=左对齐,center=居中,right=右对齐,default=center,sec=style,label=对齐" l10n:"-"`

	Advanced core.AdvancedProps `json:"advanced" ct:"group"`
}

func (c *Component) Validate(node *core.Node, ids map[string]bool) (err error) {
	if err = core.ValidateNodeID(node.ID, node.Name, ids); err != nil {
		return err
	}
	if len(node.Children) > 0 {
		return fmt.Errorf("节点 %s: 计数器为原子组件，不允许子节点", node.ID)
	}
	p, derr := core.DecodeProps[Props](node.Props)
	if derr != nil {
		return fmt.Errorf("节点 %s props 反序列化失败: %w", node.ID, derr)
	}
	if p.Decimals < 0 || p.Decimals > 6 {
		return fmt.Errorf("节点 %s: 小数位需在 0~6 之间", node.ID)
	}
	if msg := integerInputError(&p); msg != "" {
		return fmt.Errorf("节点 %s: %s", node.ID, msg)
	}
	switch p.Align {
	case "", "left", "center", "right":
	default:
		return fmt.Errorf("节点 %s: 无效的对齐 %q", node.ID, p.Align)
	}
	if adv := core.AdvancedOf(&p); adv != nil {
		if err = core.ValidateAdvanced(adv, node.ID, ids); err != nil {
			return err
		}
	}
	if err = core.ValidateSpec(&p, node.ID); err != nil {
		return err
	}
	return nil
}

func formatNum(v float64, decimals int) string {
	return strconv.FormatFloat(v, 'f', decimals, 64)
}

func formatNumSep(v float64, decimals int, sep bool) string {
	s := formatNum(v, decimals)
	if !sep {
		return s
	}
	neg := strings.HasPrefix(s, "-")
	if neg {
		s = s[1:]
	}
	intPart, decPart, hasDec := strings.Cut(s, ".")
	if len(intPart) <= 3 {
		if neg {
			return "-" + s
		}
		return s
	}
	var b strings.Builder
	if neg {
		b.WriteByte('-')
	}
	rem := len(intPart) % 3
	if rem > 0 {
		b.WriteString(intPart[:rem])
	}
	for i := rem; i < len(intPart); i += 3 {
		if i > 0 {
			b.WriteByte(',')
		}
		b.WriteString(intPart[i : i+3])
	}
	if hasDec {
		b.WriteByte('.')
		b.WriteString(decPart)
	}
	return b.String()
}

// formatInt 只给整数模式（小数位 0）用；入参的整数性由 Validate 的
// integerInputError 守住，所以这里不会发生静默取整。
func formatInt(v float64) string {
	return strconv.FormatFloat(v, 'f', 0, 64)
}

// 整数模式最终由 CSS counter(<integer>) 显示，非整数入参只可能被 'f',0 静默取整：
// 编辑器按原值显示 4.5、发布页显示 5，两处不一致且没人知道为什么。所以整数模式
// 直接把非整数入参判为校验错误，并给出改法（调小数位或改取值）。
func integerInputError(p *Props) string {
	if p.Decimals != 0 {
		return ""
	}
	var bad []string
	if start := p.Start; start != math.Trunc(start) {
		bad = append(bad, "起始值="+strconv.FormatFloat(start, 'f', -1, 64))
	}
	if end := p.End; end != math.Trunc(end) {
		bad = append(bad, "结束值="+strconv.FormatFloat(end, 'f', -1, 64))
	}
	if len(bad) == 0 {
		return ""
	}
	return "整数模式（小数位 0）的 " + strings.Join(bad, "、") +
		" 不是整数，发布页会取整成不同数字；要显示小数请把「小数位」调到 1 以上，或把取值改成整数"
}

//go:embed counter.css
var counterCSS string

func compileCSS(id string, p *Props, b *core.CSSBuckets) {
	sel := "." + core.NodeClass(id)

	align := p.Align
	if align == "" {
		align = "center"
	}
	fontSize := p.FontSize
	if fontSize == "" {
		fontSize = "2rem"
	}
	color := p.Color
	if color == "" {
		color = "inherit"
	}
	dur := p.Duration
	if dur <= 0 {
		dur = 2
	}

	vars := map[string]string{
		"align":       align,
		"fontSize":    fontSize,
		"color":       color,
		"cssCounter":  core.BoolVar(!p.Odometer && p.Decimals == 0 && !p.ThousandsSep),
		"from":        formatInt(p.Start),
		"to":          formatInt(p.End),
		"duration":    strconv.FormatFloat(dur, 'f', -1, 64) + "s",
		"labelColor":  strings.TrimSpace(p.LabelColor),
		"hasSublabel": core.BoolVar(strings.TrimSpace(p.Sublabel) != ""),
	}
	if err := core.ApplyComponentCSSTmpl(b, sel, counterCSS, vars); err != nil {
		core.ReportCSSCompileFailure("counter", err)
	}
}

//go:embed counter.html
var counterTemplate string
