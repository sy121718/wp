package divider

import (
	_ "embed"
	"fmt"
	"strings"

	"go_wp/pkg/builder/core"
)

const Type = "core.divider"

const (
	LineSolid  = "solid"
	LineDashed = "dashed"
	LineDotted = "dotted"
	LineDouble = "double"
)

const (
	InsetNone = "none"
	InsetText = "text"
	InsetIcon = "icon"
)

const (
	PosCenter = "center"
	PosLeft   = "left"
	PosRight  = "right"
)

var insetIconNames = map[string]string{
	"star":    "star",
	"diamond": "diamond",
	"dot":     "circle",
}

type Inset struct {
	Kind string `json:"kind,omitempty" ct:"select,none=纯线,text=嵌入文本,icon=嵌入图标,default=none,sec=content,label=样式" l10n:"-"`

	Text string `json:"text,omitempty" ct:"text,maxlen=50,sec=content,label=文案,showif=kind:text" l10n:"text"`

	FontSize   string `json:"fontSize,omitempty" ct:"dimension,maxlen=30,sec=style,label=字号,showif=kind:text|icon" l10n:"-"`
	FontWeight string `json:"fontWeight,omitempty" ct:"select,400=常规,500=中等,600=半粗,700=粗体,sec=style,label=字重,showif=kind:text" l10n:"-"`
	Color      string `json:"color,omitempty" ct:"color,maxlen=200,sec=style,label=嵌入颜色,showif=kind:text|icon" l10n:"-"`

	IconName string `json:"iconName,omitempty" ct:"icon,sec=content,label=嵌入图标,showif=kind:icon" l10n:"-"`

	Position string `json:"position,omitempty" ct:"select,center=居中,left=靠左,right=靠右,default=center,sec=content,label=位置,showif=kind:text|icon" l10n:"-"`

	Spacing string `json:"spacing,omitempty" ct:"dimension,maxlen=20,sec=style,label=间距,showif=kind:text|icon" l10n:"-"`
}

type Props struct {
	Style string `json:"style,omitempty" ct:"select,solid=实线,dashed=虚线,dotted=点线,double=双线,default=solid,sec=style,label=线型" l10n:"-"`

	Weight string `json:"weight,omitempty" ct:"dimension,maxlen=20,sec=style,label=线粗" l10n:"-"`

	Align string `json:"align,omitempty" ct:"select,left=左对齐,center=居中,right=右对齐,default=center,sec=style,label=对齐" l10n:"-"`

	Color string `json:"color,omitempty" ct:"color,maxlen=200,sec=style,label=线条颜色" l10n:"-"`

	// group 让嵌入子字段（kind/text/iconName/…）进入检查器与组件 schema：
	// 没有它时 ParseControls 会整块跳过嵌套结构，嵌入功能在编辑器里不可达，
	// Translatable 声明的 text 也会因为找不到控件而拿不到 maxlen 元数据。
	Inset Inset `json:"inset,omitempty" ct:"group"`

	Advanced core.AdvancedProps `json:"advanced" ct:"group"`
}

var Widget = core.Atom[Props]{
	Spec: core.AtomSpec[Props]{
		DisplayName:     "分隔线",
		Hint:            "内容分隔",
		PaletteCategory: core.PaletteCategoryBasic,
		DefaultProps: map[string]any{
			"style":  "solid",
			"weight": "1px",
		},
		TypeName:      Type,
		Cacheable:     true,
		ValidateExtra: validateExtra,
	},
}

// resolveInsetIconInner 解析镶嵌图标 SVG 内部路径：兼容历史别名（dot → circle），其余直取唯一图标库。
func resolveInsetIconInner(name string) (string, bool) {
	trimmed := strings.TrimSpace(name)
	if trimmed == "" {
		return "", false
	}
	if mapped, ok := insetIconNames[trimmed]; ok {
		return core.IconInner(mapped)
	}
	return core.IconInner(trimmed)
}

func validateExtra(p *Props, nodeID string) (err error) {
	if p.Weight != "" && !core.IsSafeCSSValue(p.Weight) {
		return fmt.Errorf("无效的线粗: %q", p.Weight)
	}
	if p.Color != "" && !core.IsSafeCSSValue(p.Color) {
		return fmt.Errorf("无效的线条颜色: %q", p.Color)
	}
	if p.Inset.Kind == InsetText && p.Inset.Text == "" {
		return fmt.Errorf("文本嵌入必须提供文案")
	}
	if p.Inset.Kind == InsetIcon {
		if _, ok := resolveInsetIconInner(p.Inset.IconName); !ok {
			return fmt.Errorf("无效的内置图标: %q", p.Inset.IconName)
		}
	}
	if p.Inset.Spacing != "" && !core.IsSafeCSSValue(p.Inset.Spacing) {
		return fmt.Errorf("无效的嵌入间距: %q", p.Inset.Spacing)
	}
	if p.Inset.FontSize != "" && !core.IsSafeCSSValue(p.Inset.FontSize) {
		return fmt.Errorf("无效的嵌入字号: %q", p.Inset.FontSize)
	}
	if p.Inset.Color != "" && !core.IsSafeCSSValue(p.Inset.Color) {
		return fmt.Errorf("无效的嵌入颜色: %q", p.Inset.Color)
	}
	return nil
}

//go:embed divider.css
var dividerCSS string

// alignFallbackWidth 是「未设宽度且对齐非居中」时的兜底宽度：满宽元素左右对齐
// 没有可位移的空间，检查器里的对齐就成了死控件。给一半宽度，对齐立刻可见。
const alignFallbackWidth = "50%"

// alignMargins 是一档断点下对齐要占用的外边距；空串表示该侧不产出声明。
type alignMargins struct {
	left  string
	right string
}

func compileCSS(id string, p *Props, b *core.CSSBuckets) {
	sel := "." + core.NodeClass(id)

	hasInset := !(p.Inset.Kind == InsetNone || p.Inset.Kind == "")

	leftFlex, rightFlex := "1", "1"
	switch p.Inset.Position {
	case PosLeft:
		leftFlex, rightFlex = "0.5", "1.5"
	case PosRight:
		leftFlex, rightFlex = "1.5", "0.5"
	}

	align := p.Align
	switch align {
	case PosLeft, PosRight:
	default:
		align = PosCenter
	}

	// 宽度按端继承：空端沿用上一档（与 core.ResponsiveString.Effective 同口径）。
	// 对齐只在宽度是明确值时输出——auto / 100% 已经是满宽（页脚分隔线就是靠
	// 外边距内缩的），此时再写 margin:auto 只会把作者的外边距吃掉。
	width := [3]string{}
	width[0] = strings.TrimSpace(p.Advanced.Width.Desktop)
	width[1] = firstNonEmpty(strings.TrimSpace(p.Advanced.Width.Tablet), width[0])
	width[2] = firstNonEmpty(strings.TrimSpace(p.Advanced.Width.Mobile), width[1])

	fallback := ""
	if width[0] == "" && align != PosCenter {
		fallback = alignFallbackWidth
	}
	rootWidth := fallback
	if rootWidth == "" && hasInset {
		rootWidth = "100%"
	}
	margins := alignmentMargins(align, width, fallback)

	vars := map[string]string{
		"no_inset":          core.BoolVar(!hasInset),
		"has_inset":         core.BoolVar(hasInset),
		"line_decl":         lineDecl(p),
		"left_flex":         leftFlex,
		"right_flex":        rightFlex,
		"root_width":        rootWidth,
		"inset_spacing":     p.Inset.Spacing,
		"inset_font_size":   p.Inset.FontSize,
		"inset_font_weight": p.Inset.FontWeight,
		"inset_color":       p.Inset.Color,
	}
	for i, bp := range []string{core.BreakpointDesktop, core.BreakpointTablet, core.BreakpointMobile} {
		vars["ml_"+bp] = margins[i].left
		vars["mr_"+bp] = margins[i].right
	}

	if err := core.ApplyComponentCSSTmpl(b, sel, dividerCSS, vars); err != nil {
		panic(fmt.Sprintf("divider 组件样式解析失败: %v", err))
	}
}

// alignmentMargins 只写「自动边」：对齐是单值字段，桌面档的声明会向窄端继承，
// 所以只在最早生效的一档输出；另一侧留给作者的高级外边距。
func alignmentMargins(align string, width [3]string, fallback string) [3]alignMargins {
	var out [3]alignMargins
	emitted := false
	for i := 0; i < len(out); i++ {
		w := width[i]
		if w == "" {
			w = fallback
		}
		if emitted || !definiteWidth(w) {
			continue
		}
		emitted = true
		switch align {
		case PosLeft:
			out[i].right = "auto"
		case PosRight:
			out[i].left = "auto"
		default:
			out[i].left, out[i].right = "auto", "auto"
		}
	}
	return out
}

// definiteWidth 判定宽度是否留下可位移空间：空 / auto / 100% 都是满宽。
func definiteWidth(w string) bool {
	switch strings.ToLower(strings.TrimSpace(w)) {
	case "", "auto", "100%":
		return false
	}
	return true
}

func firstNonEmpty(values ...string) string {
	for _, v := range values {
		if v != "" {
			return v
		}
	}
	return ""
}

func lineDecl(p *Props) string {
	style := p.Style
	if style == "" {
		style = LineSolid
	}
	weight := p.Weight
	if weight == "" {
		weight = "1px"
	}
	if style == LineDouble && weight == "1px" {
		weight = "3px"
	}
	return core.CSSDecl("border-top", weight, style, lineColor(p))
}

func lineColor(p *Props) string {
	if p.Color == "" {
		return "currentColor"
	}
	return p.Color
}

func init() {
	core.Register(Widget, nodeViewOf)
	core.RegisterTemplate("divider", dividerTemplate)
}

//go:embed divider.jet
var dividerTemplate string
