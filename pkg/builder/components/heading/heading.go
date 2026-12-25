package heading

import (
	_ "embed"
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"go_wp/pkg/builder/core"
)

const Type = "core.heading"

type DecorProps struct {
	Decoration string `json:"decoration,omitempty" ct:"select,none=无,underline=下划线,line-through=删除线,sec=style,label=文字装饰" l10n:"-"`

	DecorationColor string `json:"decorationColor,omitempty" ct:"color,maxlen=100,sec=style,label=装饰线颜色" l10n:"-"`
}

type Binding struct {
	Field string `json:"field,omitempty" ct:"bindingfield,maxlen=60,sec=content,label=内容字段" l10n:"-"`

	Fallback string `json:"fallback,omitempty" ct:"text,maxlen=500,sec=content,label=绑定回退文案" l10n:"text"`
}

type Props struct {
	AnchorID string `json:"anchorId,omitempty" ct:"string,maxlen=64,sec=content,label=页内锚点ID,placeholder=如 section-about" l10n:"-"`

	Text string `json:"text,omitempty" ct:"text,maxlen=500,sec=content,label=标题文本" l10n:"text,maxRunes=500"`

	Binding *Binding `json:"binding,omitempty" ct:"group"`

	Tag string `json:"tag,omitempty" ct:"select,h1=一级标题,h2=二级标题,h3=三级标题,h4=四级标题,h5=五级标题,h6=六级标题,div=区块,span=行内,default=h2,sec=content,label=语义标签" l10n:"-"`

	Typography core.TextStyle `json:"typography,omitempty"`

	Weight string `json:"weight,omitempty" ct:"select,300=细体(300),400=常规(400),500=中等(500),600=半粗(600),700=粗体(700),800=特粗(800),900=重黑(900),100=极细(100),200=纤细(200),regular=常规(旧),medium=中等(旧),semibold=半粗(旧),bold=粗体(旧),sec=style,label=字重" l10n:"-"`

	LetterSpacing string `json:"letterSpacing,omitempty" ct:"dimension,maxlen=20,sec=style,label=字间距" l10n:"-"`

	Transform string `json:"transform,omitempty" ct:"select,none=无,uppercase=全大写,lowercase=全小写,capitalize=首字母大写,sec=style,label=大小写转换" l10n:"-"`

	Decor DecorProps `json:"decor,omitempty" ct:"group"`

	Color string `json:"color,omitempty" ct:"color,maxlen=200,sec=style,label=文字颜色" l10n:"-"`

	LineClamp int `json:"lineClamp,omitempty" ct:"slider,min=0,max=6,step=1,sec=style,label=最多显示行数"`

	// TextShadow* 文字阴影：偏移与模糊都是「数值 + 单位」，颜色独立。
	// 旧版是 subtle/strong 两档写死的预设，作者调不出想要的效果；
	// 用 dimension 而非 int 是为了让单位可选（px / em / rem 在响应式字号下差别很大）。
	TextShadowX     string `json:"textShadowX,omitempty" ct:"dimension,maxlen=20,sec=style,label=阴影水平偏移" l10n:"-"`
	TextShadowY     string `json:"textShadowY,omitempty" ct:"dimension,maxlen=20,sec=style,label=阴影垂直偏移" l10n:"-"`
	TextShadowBlur  string `json:"textShadowBlur,omitempty" ct:"dimension,maxlen=20,sec=style,label=阴影模糊" l10n:"-"`
	TextShadowColor string `json:"textShadowColor,omitempty" ct:"color,maxlen=200,sec=style,label=阴影颜色" l10n:"-"`

	// TextStrokeWidth 文字描边粗细；空 = 无描边。颜色跟随文字色。
	TextStrokeWidth string `json:"textStrokeWidth,omitempty" ct:"dimension,maxlen=20,sec=style,label=文字描边粗细" l10n:"-"`

	Subtitle string `json:"subtitle,omitempty" ct:"text,maxlen=200,sec=content,label=副标题" l10n:"text"`

	SubtitleColor string `json:"subtitleColor,omitempty" ct:"color,maxlen=200,sec=style,label=副标题颜色" l10n:"-"`

	SubtitleFontSize string `json:"subtitleFontSize,omitempty" ct:"dimension,maxlen=30,sec=style,label=副标题字号" l10n:"-"`

	SubtitleFontWeight string `json:"subtitleFontWeight,omitempty" ct:"select,400=常规,500=中等,600=半粗,700=粗体,default=600,sec=style,label=副标题字重" l10n:"-"`

	// SubtitleSpacing 副标题与主标题的间距：九宫格模式下即网格行间距。
	SubtitleSpacing string `json:"subtitleSpacing,omitempty" ct:"dimension,maxlen=30,sec=style,label=副标题与主标题间距" l10n:"-"`

	// SubtitlePos 副标题相对主标题的位置：3×3 九宫格，值形如 "top-left" / "bottom-center"。
	// 空值等同 "top-left"（历史默认：副标题在主标题上方、左对齐）。
	SubtitlePos string `json:"subtitlePos,omitempty" ct:"gridpos,sec=content,label=副标题位置" l10n:"-"`

	Align Align `json:"align,omitempty" ct:"ralign,sec=layout,label=对齐"`

	HighlightColor   string `json:"highlightColor,omitempty" ct:"color,maxlen=200,sec=style,label=高亮背景色" l10n:"-"`
	HighlightPadding string `json:"highlightPadding,omitempty" ct:"dimension,maxlen=30,sec=style,label=高亮内边距" l10n:"-"`
	HighlightRadius  string `json:"highlightRadius,omitempty" ct:"dimension,maxlen=30,sec=style,label=高亮圆角" l10n:"-"`

	TextAnim string `json:"textAnim,omitempty" ct:"select,=无,chars=逐字,words=逐词,sec=style,label=文本动画" l10n:"-"`

	// TextAnimEffect 选分段入场的关键帧；TextAnim 决定怎么拆、本项决定怎么动。
	// 取值来自 Motion Prompt 的 #2-120（模糊显字）、#2-026（字距展开）、
	// #2-019（打字机）的运动规格，按本组件的分段 DOM 自行重写。
	TextAnimEffect string `json:"textAnimEffect,omitempty" ct:"select,=上浮淡入,rise=上浮淡入,blur=模糊显字,spread=字距展开,type=打字机,wave=波浪起伏,glitch=故障抖动,clip=遮罩揭开,sec=style,label=文字动效" l10n:"-"`

	TextAnimDelay int `json:"textAnimDelay,omitempty" ct:"int,min=10,max=200,sec=style,label=字间延迟(ms)"`

	ClipReveal bool `json:"clipReveal,omitempty" ct:"bool,sec=style,label=整段遮罩揭开"`

	Advanced core.AdvancedProps `json:"advanced" ct:"group"`
}

type Align struct {
	Desktop string `json:"desktop,omitempty" l10n:"-"`
	Tablet  string `json:"tablet,omitempty" l10n:"-"`
	Mobile  string `json:"mobile,omitempty" l10n:"-"`
}

type Responsive struct {
	Desktop string `json:"desktop,omitempty"`
	Tablet  string `json:"tablet,omitempty"`
	Mobile  string `json:"mobile,omitempty"`
}

var atomWidget = core.Atom[Props]{
	Spec: core.AtomSpec[Props]{
		DisplayName:     "标题",
		Hint:            "文字标题",
		PaletteCategory: core.PaletteCategoryBasic,
		DefaultProps: map[string]any{
			"text": "新标题",
			"tag":  "h2",
		},
		TypeName:    Type,
		Cacheable:   true,
		ContentKeys: []string{"text"},

		ValidateExtra: validateExtra,
	},
}

type component struct{ core.Atom[Props] }

var Widget = component{atomWidget}
var anchorIDRe = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9_-]{0,63}$`)

func (c component) Validate(node *core.Node, ids map[string]bool) error {
	if err := c.Atom.Validate(node, ids); err != nil {
		return err
	}
	p, err := core.DecodeProps[Props](node.Props)
	if err != nil {
		return err
	}
	if p.AnchorID == "" {
		return nil
	}
	if !anchorIDRe.MatchString(p.AnchorID) {
		return fmt.Errorf("节点 %s: 标题锚点格式无效: %q", node.ID, p.AnchorID)
	}
	if ids[p.AnchorID] {
		return fmt.Errorf("节点 %s: 标题锚点重复: %q", node.ID, p.AnchorID)
	}
	ids[p.AnchorID] = true
	return nil
}

var (
	weightTokenMap = map[string]int{"regular": 400, "medium": 500, "semibold": 600, "bold": 700}
	decorationMap  = map[string]bool{"none": true, "underline": true, "line-through": true}

	fieldPathRe = regexpCompile(`^[a-z][a-z0-9_]*\.[a-zA-Z][a-zA-Z0-9_]*$`)
)

func regexpCompile(pat string) *regexp.Regexp { return regexp.MustCompile(pat) }

func resolveWeight(w string) (value string, err error) {
	if w == "" {
		return "", nil
	}
	if v, ok := weightTokenMap[strings.ToLower(w)]; ok {
		return strconv.Itoa(v), nil
	}
	n, e := strconv.Atoi(w)
	if e != nil || n < 100 || n > 900 || n%100 != 0 {
		return "", fmt.Errorf("无效的字重: %q", w)
	}
	return w, nil
}

func validateExtra(p *Props, nodeID string) (err error) {
	// 非法配置先于“缺内容”判定：同时存在两类问题时必须保持普通错误。
	if p.Binding != nil && p.Binding.Field != "" {
		if !fieldPathRe.MatchString(p.Binding.Field) {
			return fmt.Errorf("无效的绑定字段路径: %q", p.Binding.Field)
		}
	}
	if p.Decor.Decoration != "" && !decorationMap[p.Decor.Decoration] {
		return fmt.Errorf("无效的文本装饰: %q", p.Decor.Decoration)
	}
	if _, err = resolveWeight(p.Weight); err != nil {
		return err
	}
	if _, ok := textAnimEffects[p.TextAnimEffect]; !ok {
		return fmt.Errorf("无效的文字动效: %q", p.TextAnimEffect)
	}
	if err = core.ValidateTextStyle(nodeID, &p.Typography); err != nil {
		return err
	}
	hasText := p.Text != ""
	hasBinding := p.Binding != nil && p.Binding.Field != ""
	if !hasText && !hasBinding {
		return fmt.Errorf("%w: 必须提供静态文本或 CMS 绑定", core.ErrIncompleteNode)
	}
	return nil
}

// textAnimEffects 把 ct 的选项值映射到组件私有的关键帧名。
// 私有帧放在 heading.css，不进 core/keyframes 的 61 条共享词汇表，
// 因而不需要改 keyframes_vocab_boundary_test.go 的计数断言。
var textAnimEffects = map[string]string{
	"":       "sky-fade-in-up",
	"rise":   "sky-fade-in-up",
	"blur":   "sky-h-blur-in",
	"spread": "sky-h-spread-in",
	"type":   "sky-h-type-in",
	"wave":   "sky-h-wave-in",
	"glitch": "sky-h-glitch-in",
	"clip":   "sky-h-clip-in",
}

func textAnimOn(p *Props) bool {
	return p.TextAnim != "" && p.HighlightColor == ""
}

func textAnimKeyframe(p *Props) string {
	return textAnimEffects[p.TextAnimEffect]
}

//go:embed heading.css
var headingCSS string

func typoDecls(p *Props, bp string) string {
	return strings.Join(p.Typography.BreakpointDecls(bp), "; ")
}

func segDelay(on bool, ms int) string {
	if !on {
		return ""
	}
	return fmt.Sprintf("%dms", ms)
}

func compileCSS(id string, p *Props, b *core.CSSBuckets) {
	sel := "." + core.NodeClass(id)

	weight := ""
	if w, err := resolveWeight(p.Weight); err == nil {
		weight = w
	}
	transform := ""
	if p.Transform != "" && p.Transform != "none" {
		transform = p.Transform
	}
	decoration := ""
	if p.Decor.Decoration != "" && p.Decor.Decoration != "none" {
		decoration = core.CSSDecl("text-decoration", p.Decor.Decoration)
		if p.Decor.DecorationColor != "" {
			decoration += " " + p.Decor.DecorationColor
		}
	}
	// 文字阴影：三项全空时不产出声明（作者没开阴影）。
	// 偏移可缺省为 0，模糊缺省为 0 —— CSS 里 0 不需要单位，直接给 "0"。
	textShadow := ""
	if p.TextShadowX != "" || p.TextShadowY != "" || p.TextShadowBlur != "" {
		color := p.TextShadowColor
		if color == "" {
			color = "rgba(0,0,0,.45)"
		}
		textShadow = orZero(p.TextShadowX) + " " + orZero(p.TextShadowY) + " " + orZero(p.TextShadowBlur) + " " + color
	}

	// 文字描边：粗细为空即无描边，颜色跟随文字色。
	stroke := ""
	if p.TextStrokeWidth != "" {
		stroke = strings.Join(core.TextStrokeDecls(p.TextStrokeWidth, "currentColor"), "; ")
	}

	alignOf := func(a string) string {
		switch a {
		case "left", "center", "right":
			return a
		}
		return ""
	}

	anim := textAnimOn(p)
	delay := p.TextAnimDelay
	if delay <= 0 {
		delay = 40
	}
	clamp := ""
	if p.LineClamp > 0 {
		clamp = strconv.Itoa(p.LineClamp)
	}

	// 未显式设置排版时跟随站点主题；作者值仍由 typo_desktop/weight 覆盖。
	// 带副标题的标题会把字体继承给内部标题节点，因此默认值必须落在根包装元素上。
	// 主题只提供一个标题基准字号；各级标题按浏览器默认比例缩放，保住 h1..h6 的层级。
	tagRatio := map[string]float64{"h1": 1, "h2": .75, "h3": .585, "h4": .5, "h5": .415, "h6": .335}
	base := "var(--sky-heading-size, 2em)"
	fontSize := base
	weightDefault := "700"
	if ratio, ok := tagRatio[p.Tag]; ok {
		if ratio != 1 {
			fontSize = fmt.Sprintf("calc(%s * %g)", base, ratio)
		}
	} else {
		fontSize, weightDefault = "var(--sky-heading-size, 1em)", "inherit"
	}
	fontFamily := "var(--sky-heading-font, inherit)"
	fontWeight := "var(--sky-heading-weight, " + weightDefault + ")"
	if weight != "" {
		fontWeight = weight
	}
	textColor := "var(--sky-heading-color, inherit)"
	if p.Color != "" {
		textColor = p.Color
	}
	// 说明：这里曾导出 "scope" 供 CSS 用 :has(+ {{scope}}) 反向选中副标题。
	// 副标题改成容器内元素后不再需要，变量表里删掉了它 ——
	// 样式模板会对「导出了但没用到」的变量报错。
	vars := map[string]string{
		"typo_desktop":    typoDecls(p, core.BreakpointDesktop),
		"typo_tablet":     typoDecls(p, core.BreakpointTablet),
		"typo_mobile":     typoDecls(p, core.BreakpointMobile),
		"font_family":     fontFamily,
		"font_size":       fontSize,
		"font_weight":     fontWeight,
		"letter_spacing":  p.LetterSpacing,
		"transform":       transform,
		"decoration":      decoration,
		"text_color":      textColor,
		"text_shadow":     textShadow,
		"stroke":          stroke,
		"align_desktop":   alignOf(p.Align.Desktop),
		"align_tablet":    alignOf(p.Align.Tablet),
		"align_mobile":    alignOf(p.Align.Mobile),
		"hl_color":        p.HighlightColor,
		"hl_padding":      p.HighlightPadding,
		"hl_radius":       p.HighlightRadius,
		"sub_font_size":   p.SubtitleFontSize,
		"sub_font_weight": p.SubtitleFontWeight,
		"sub_spacing":     p.SubtitleSpacing,
		"sub_color":       p.SubtitleColor,
		"text_anim":       core.BoolVar(anim),
		"text_anim_kf":    textAnimKeyframe(p),
		// 每个私有帧只在选中对应效果时产出，避免每份标题 CSS 都背全部关键帧。
		"text_anim_blur":   core.BoolVar(anim && p.TextAnimEffect == "blur"),
		"text_anim_spread": core.BoolVar(anim && p.TextAnimEffect == "spread"),
		"text_anim_type":   core.BoolVar(anim && p.TextAnimEffect == "type"),
		"text_anim_wave":   core.BoolVar(anim && p.TextAnimEffect == "wave"),
		"text_anim_glitch": core.BoolVar(anim && p.TextAnimEffect == "glitch"),
		"text_anim_clip":   core.BoolVar(p.ClipReveal || (anim && p.TextAnimEffect == "clip")),
		"clip_reveal":      core.BoolVar(p.ClipReveal),
		"clamp":            clamp,
	}

	for i := 1; i <= 20; i++ {
		vars[fmt.Sprintf("seg_d%d", i)] = segDelay(anim, (i-1)*delay)
	}
	vars["seg_d21"] = segDelay(anim, 20*delay)

	if err := core.ApplyComponentCSSTmpl(b, sel, headingCSS, vars); err != nil {

		core.ReportCSSCompileFailure("heading", err)
	}
}

func init() {
	core.Register(Widget, nodeViewOf)
	core.RegisterTemplate("heading", headingTemplate)
}

//go:embed heading.jet
var headingTemplate string

// orZero 空值补成 "0"：阴影的偏移/模糊在 CSS 里可以省略，但 shadow 的
// 三个长度按顺序解析，缺一个就会把颜色当成模糊值 —— 必须占位。
func orZero(v string) string {
	if strings.TrimSpace(v) == "" {
		return "0"
	}
	return v
}
