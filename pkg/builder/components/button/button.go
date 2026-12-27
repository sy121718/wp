package button

import (
	_ "embed"
	"fmt"
	"regexp"
	"strings"

	"go_wp/pkg/builder/core"
)

const Type = "core.button"

const (
	ActionInternal = "internal"
	ActionExternal = "external"
	ActionAnchor   = "anchor"
	ActionNative   = "native"
	ActionModal    = "modal"
	ActionLink     = "link"
)

const (
	SizeXS = "xs"
	SizeSM = "sm"
	SizeMD = "md"
	SizeLG = "lg"
	SizeXL = "xl"
)

const (
	VariantSolid   = "solid"
	VariantOutline = "outline"
	VariantSoft    = "soft"
	VariantGhost   = "ghost"
)

var sizePresets = map[string][2]string{
	SizeXS: {"4px 10px", "0.75rem"},
	SizeSM: {"6px 14px", "0.875rem"},
	SizeMD: {"10px 20px", "1rem"},
	SizeLG: {"12px 26px", "1.125rem"},
	SizeXL: {"16px 34px", "1.25rem"},
}

// Icon 是按钮图标。取自唯一图标源（pkg/view/ui/icons，1867 个），
// 不再维护组件内的图标白名单 —— 白名单曾把可选图标卡死在 8 个。
type Icon struct {
	Source string `json:"source,omitempty" ct:"select,builtin=内置图标,media=媒体库图片,default=builtin,sec=content,label=图标来源" l10n:"-"`

	Name string `json:"name,omitempty" ct:"icon,sec=content,label=图标,showif=source:builtin" l10n:"-"`

	URL string `json:"url,omitempty" ct:"media,sec=content,label=图标图片,showif=source:media" l10n:"-"`

	Position string `json:"position,omitempty" ct:"select,prefix=图标在前,suffix=图标在后,top=图标在上,bottom=图标在下,default=prefix,sec=content,label=图标位置" l10n:"-"`

	Spacing string `json:"spacing,omitempty" ct:"dimension,maxlen=20,sec=style,label=图标间距" l10n:"-"`

	HoverShift string `json:"hoverShift,omitempty" ct:"dimension,maxlen=20,sec=style,label=悬停位移" l10n:"-"`

	Size string `json:"size,omitempty" ct:"dimension,maxlen=20,sec=style,label=图标尺寸" l10n:"-"`
}

// iconSource 归一化图标来源：未选时按内置图标处理。
func (i *Icon) iconSource() string {
	if i.Source == "" {
		return "builtin"
	}
	return i.Source
}

// hasContent 判断该来源下是否真的配了图标：内置图标看名字，媒体图片看地址。
func (i *Icon) hasContent() bool {
	if i.iconSource() == "media" {
		return i.URL != ""
	}
	return i.Name != ""
}

type Block struct {
	Desktop bool `json:"desktop,omitempty" ct:"bool,sec=layout,label=桌面端全宽按钮"`
	Tablet  bool `json:"tablet,omitempty" ct:"bool,sec=layout,label=平板端全宽按钮"`
	Mobile  bool `json:"mobile,omitempty" ct:"bool,sec=layout,label=手机端全宽按钮"`
}

type Binding struct {
	Field string `json:"field,omitempty" ct:"bindingfield,maxlen=60,sec=content,label=链接绑定字段,showif=action:link" l10n:"-"`
}

type Props struct {
	Text string `json:"text,omitempty" ct:"string,maxlen=200,sec=content,label=按钮文字" l10n:"plain"`

	Binding *Binding `json:"binding,omitempty" ct:"group"`

	Action string `json:"action,omitempty" ct:"select,internal=站内链接,external=外部链接,anchor=页内锚点,native=电话/邮件,modal=弹窗,link=自定义链接,default=external,sec=content,label=点击动作" l10n:"-"`

	Value string `json:"value,omitempty" ct:"string,maxlen=500,sec=content,label=目标地址" l10n:"-"`

	Target string `json:"target,omitempty" ct:"select,self=当前窗口,blank=新窗口,default=self,sec=content,label=打开方式" l10n:"-"`

	Rel string `json:"rel,omitempty" ct:"select,none=常规链接,nofollow=加 nofollow,sponsored=赞助链接,default=none,sec=content,label=链接关系" l10n:"-"`

	Transform string `json:"transform,omitempty" ct:"select,none=无,uppercase=全大写,lowercase=全小写,capitalize=首字母大写,sec=style,label=大小写转换" l10n:"-"`

	Icon *Icon `json:"icon,omitempty" ct:"group"`

	Size string `json:"size,omitempty" ct:"select,xs=特小,sm=小,md=中,lg=大,xl=特大,default=md,sec=style,label=按钮尺寸" l10n:"-"`

	HoverBorderColor string `json:"hoverBorderColor,omitempty" ct:"color,maxlen=200,sec=border,label=悬停边框色" l10n:"-"`

	HoverShadow string `json:"hoverShadow,omitempty" ct:"select,sm=小,md=中,lg=大,xl=特大,sec=border,label=悬停阴影" l10n:"-"`

	HoverBg string `json:"hoverBg,omitempty" ct:"color,maxlen=200,sec=background,label=悬停背景色" l10n:"-"`

	HoverColor  string `json:"hoverColor,omitempty" ct:"color,maxlen=200,sec=style,label=悬停文字色" l10n:"-"`
	Block       Block  `json:"block,omitempty" ct:"group"`
	Variant     string `json:"variant,omitempty" ct:"select,solid=实心填充,outline=线框描边,soft=浅底柔和,ghost=透明幽灵,default=solid,sec=style,label=按钮形态" l10n:"-"`
	PressEffect string `json:"pressEffect,omitempty" ct:"select,=标准按压,jelly=果冻弹跳,sec=style,label=按压手感" l10n:"-"`
	Magnetic    bool   `json:"magnetic,omitempty" ct:"bool,sec=motion,label=磁吸指针跟随"`
	HoldMs      int    `json:"holdMs,omitempty" ct:"int,min=0,max=5000,sec=content,label=按住确认时长(ms)" l10n:"-"`
	Palette     string `json:"palette,omitempty" ct:"select,=跟随主题主色,primary=主色,secondary=辅色,accent=强调色,success=成功,warning=警告,danger=危险,neutral=中性,sec=style,label=语义色板" l10n:"-"`

	HoverLift string `json:"hoverLift,omitempty" ct:"dimension,maxlen=20,sec=transform,label=悬停上浮" l10n:"-"`

	Rotate string `json:"rotate,omitempty" ct:"dimension,maxlen=20,sec=transform,label=旋转" l10n:"-"`

	TranslateX string `json:"translateX,omitempty" ct:"dimension,maxlen=20,sec=transform,label=水平偏移" l10n:"-"`
	TranslateY string `json:"translateY,omitempty" ct:"dimension,maxlen=20,sec=transform,label=垂直偏移" l10n:"-"`

	Scale string `json:"scale,omitempty" ct:"safe,maxlen=20,sec=transform,label=缩放" l10n:"-"`

	SkewX string `json:"skewX,omitempty" ct:"dimension,maxlen=20,sec=transform,label=倾斜 X" l10n:"-"`
	SkewY string `json:"skewY,omitempty" ct:"dimension,maxlen=20,sec=transform,label=倾斜 Y" l10n:"-"`

	FlipX bool `json:"flipX,omitempty" ct:"bool,sec=transform,label=水平翻转"`
	FlipY bool `json:"flipY,omitempty" ct:"bool,sec=transform,label=垂直翻转"`

	HoverRotate     string `json:"hoverRotate,omitempty" ct:"dimension,maxlen=20,sec=transform,label=悬停旋转" l10n:"-"`
	HoverTranslateX string `json:"hoverTranslateX,omitempty" ct:"dimension,maxlen=20,sec=transform,label=悬停水平偏移" l10n:"-"`
	HoverTranslateY string `json:"hoverTranslateY,omitempty" ct:"dimension,maxlen=20,sec=transform,label=悬停垂直偏移" l10n:"-"`
	HoverScale      string `json:"hoverScale,omitempty" ct:"safe,maxlen=20,sec=transform,label=悬停缩放" l10n:"-"`
	HoverSkewX      string `json:"hoverSkewX,omitempty" ct:"dimension,maxlen=20,sec=transform,label=悬停倾斜 X" l10n:"-"`
	HoverSkewY      string `json:"hoverSkewY,omitempty" ct:"dimension,maxlen=20,sec=transform,label=悬停倾斜 Y" l10n:"-"`

	TransitionDuration string `json:"transitionDuration,omitempty" ct:"dimension,maxlen=20,unit=ms,sec=motion,label=过渡时长" l10n:"-"`

	TransitionEasing string `json:"transitionEasing,omitempty" ct:"select,=随主题,linear=线性,ease=缓入缓出,ease-in=缓入,ease-out=缓出,ease-in-out=先缓入再缓出,sec=motion,label=缓动曲线" l10n:"-"`

	TransitionDelay string `json:"transitionDelay,omitempty" ct:"dimension,maxlen=20,unit=ms,default=0ms,sec=motion,label=过渡延迟" l10n:"-"`

	// 这两个字段只管媒体库图片（SVG 内联图标没有加载问题），
	// 所以只在「图标来源 = 媒体库图片」时出现在面板里。
	Loading string `json:"loading,omitempty" ct:"select,=默认（继承主题）,on=开启懒加载,off=关闭懒加载,lazy=懒加载（旧）,eager=立即加载（旧）,default=,sec=content,label=图片加载,showif=icon.source:media" l10n:"-"`

	FetchPriority string `json:"fetchPriority,omitempty" ct:"select,=自动,high=高优先,low=低优先,default=,sec=content,label=加载优先级,showif=icon.source:media" l10n:"-"`

	Advanced core.AdvancedProps `json:"advanced" ct:"group"`
}

var Widget = core.Atom[Props]{
	Spec: core.AtomSpec[Props]{
		DisplayName:     "按钮",
		Hint:            "行动按钮",
		PaletteCategory: core.PaletteCategoryBasic,
		DefaultProps: map[string]any{
			"text":   "了解更多",
			"action": "internal",
			"value":  "/",
		},
		TypeName:    Type,
		ContentKeys: []string{"text"},

		ValidateExtra: validateExtra,
	},
}

var (
	internalPathRe = regexp.MustCompile(`^/[A-Za-z0-9/-]{0,200}$`)
	anchorIDRe     = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9_-]{0,63}$`)
	natualRe       = regexp.MustCompile(`^(tel:|mailto:)[^ \x00-\x20]{3,200}$`)
	fieldPathRe    = regexp.MustCompile(`^[a-z][a-z0-9_]*\.[a-zA-Z][a-zA-Z0-9_]*$`)
)

// 时间只接受数字或 CSS 时间。与主题字段一致，纯数字按毫秒处理。
var transitionTimeRE = regexp.MustCompile(`^(?:[0-9]+(?:\.[0-9]+)?|\.[0-9]+)(?:ms|s)?$`)

func transitionTime(raw string) string {
	value := strings.TrimSpace(raw)
	if !transitionTimeRE.MatchString(value) {
		return ""
	}
	if !strings.HasSuffix(value, "s") {
		return value + "ms"
	}
	return value
}

func validateExtra(p *Props, nodeID string) (err error) {
	if p.TransitionDuration != "" && transitionTime(p.TransitionDuration) == "" ||
		p.TransitionDelay != "" && transitionTime(p.TransitionDelay) == "" {
		return fmt.Errorf("按钮过渡时长和延迟需要非负的毫秒或秒数")
	}
	if err := core.ValidateColorPalette(p.Palette); err != nil {
		return err
	}
	switch p.PressEffect {
	case "", "jelly":
	default:
		return fmt.Errorf("无效的按压手感: %q", p.PressEffect)
	}
	if p.HoldMs < 0 || p.HoldMs > 5000 {
		return fmt.Errorf("按住确认时长须在 0~5000ms 之间: %d", p.HoldMs)
	}
	if p.Text == "" && (p.Binding == nil || p.Binding.Field == "") {
		return fmt.Errorf("%w: 必须提供按钮文本或动态链接绑定", core.ErrIncompleteNode)
	}
	if p.Binding != nil && p.Binding.Field != "" && !fieldPathRe.MatchString(p.Binding.Field) {
		return fmt.Errorf("无效的绑定字段路径: %q", p.Binding.Field)
	}
	if p.Binding != nil && p.Binding.Field != "" && p.Action != ActionLink {
		return fmt.Errorf("动态链接绑定仅支持 link 动作")
	}
	switch p.Action {
	case ActionInternal:
		if p.Value == "" || !internalPathRe.MatchString(p.Value) {
			return fmt.Errorf("内部页面必须提供站内路径（如 /products/xxx）")
		}
	case ActionExternal:
		if p.Value == "" || !isSafeURL(p.Value) {
			return fmt.Errorf("外部链接非法: %q", p.Value)
		}
	case ActionAnchor:
		if !anchorIDRe.MatchString(p.Value) {
			return fmt.Errorf("锚点必须提供合法元素 ID: %q", p.Value)
		}
	case ActionNative:
		if !natualRe.MatchString(p.Value) {
			return fmt.Errorf("原生动作仅支持 tel:/mailto: 协议: %q", p.Value)
		}
	case ActionModal:
		if strings.TrimSpace(p.Value) == "" {
			return fmt.Errorf("%w: 弹窗绑定必须提供目标组件 ID", core.ErrIncompleteNode)
		}
		if !anchorIDRe.MatchString(p.Value) {
			return fmt.Errorf("弹窗绑定必须提供目标组件 ID: %q", p.Value)
		}
	case ActionLink:

	default:
		return fmt.Errorf("无效的动作类型: %q", p.Action)
	}
	if p.Icon != nil {
		switch p.Icon.iconSource() {
		case "builtin":
			// 图标名对图标库校验：图标库是唯一源，组件不再维护白名单。
			if p.Icon.Name != "" {
				if _, ok := core.IconSVG(p.Icon.Name); !ok {
					return fmt.Errorf("无效的内置图标: %q", p.Icon.Name)
				}
			}
		case "media":
			if p.Icon.URL == "" || strings.ContainsAny(p.Icon.URL, " \t\"'<>`;") {
				return fmt.Errorf("无效的图标地址: %q", p.Icon.URL)
			}
		default:
			return fmt.Errorf("无效的图标源: %q", p.Icon.Source)
		}
		switch p.Icon.Position {
		case "", "prefix", "suffix", "top", "bottom":
		default:
			return fmt.Errorf("图标位置仅支持 prefix/suffix/top/bottom: %q", p.Icon.Position)
		}
	}
	return nil
}

//go:embed button.css
var buttonCSS string

func compileCSS(id string, p *Props, b *core.CSSBuckets) {
	sel := "." + core.NodeClass(id)

	sizePadding, sizeFontSize := "10px 20px", "1rem"
	if preset, ok := sizePresets[p.Size]; ok {
		sizePadding, sizeFontSize = preset[0], preset[1]
	}
	// 纯图标按钮用纵向内边距做四边等距：横向沿用文字按钮会让图标两侧过宽。
	sizePadV := strings.Fields(sizePadding)[0]

	textTransform := ""
	if p.Transform != "" && p.Transform != "none" {
		textTransform = p.Transform
	}

	iconSpacing, iconShift := "", ""
	iconStacked, iconShiftOn := false, false
	// hasIcon 指实际上会渲染出图标的场景（声明了图标且该来源有内容）。
	hasIcon := p.Icon != nil && p.Icon.hasContent()
	// 纯图标按钮：有图标、没文字。此时不再是「图标 + 文字」的横排布局，
	// 图标要居中充满按钮，四边等距（横向内边距与纵向一致），而不是沿用
	// 「左右 20px / 上下 10px」的文字内边距把图标挤成扁的。
	iconOnly := hasIcon && p.Text == ""
	if p.Icon != nil {
		iconSpacing = p.Icon.Spacing
		// 纯图标按钮没有可对齐的「另一侧」，纵横排列没有意义。
		iconStacked = !iconOnly && (p.Icon.Position == "top" || p.Icon.Position == "bottom")
		iconShift = p.Icon.HoverShift
		iconShiftOn = p.Icon.HoverShift != ""
	}

	variant := p.Variant
	switch variant {
	case VariantGhost, VariantOutline, VariantSoft:
	default:
		variant = VariantSolid
	}

	paletteColor := ""
	if p.Palette != "" {
		paletteColor = core.ResolvePaletteColor(p.Palette, "")
	}

	// 变体和色板提供基础值，各端显式覆盖统一由 CompileAdvanced 输出。
	solidBg := "var(--sky-btn-bg, var(--sky-c-primary, #2563eb))"
	contrast := "inherit"
	outlineBorder := "1px solid currentColor"
	if paletteColor != "" {
		solidBg, contrast = paletteColor, paletteColor
		outlineBorder = "1px solid " + paletteColor
	}
	softAccent := core.ResolvePaletteColor(p.Palette, "")
	hoverBg := p.HoverBg
	if hoverBg == "" {
		switch variant {
		case VariantOutline:
			hoverBg = p.Advanced.Color.Desktop
		case VariantSoft:
			hoverBg = "color-mix(in srgb, " + softAccent + " 20%, transparent)"
		}
	}
	hoverShadowValue := core.ShadowPresets[p.HoverShadow]
	hoverTransform := transformValue(p, true)

	hoverState := hoverBg != "" || p.HoverColor != "" || p.HoverBorderColor != "" ||
		hoverShadowValue != "" || hoverTransform != ""

	duration := transitionTime(p.TransitionDuration)
	delay := transitionTime(p.TransitionDelay)
	easing := p.TransitionEasing
	switch easing {
	case "ease", "linear", "ease-in", "ease-out", "ease-in-out":
	default:
		easing = ""
	}
	vars := map[string]string{
		"hasTiming":    core.BoolVar(hoverState || duration != "" || delay != "" || easing != ""),
		"duration":     duration,
		"easing":       easing,
		"sizePadding":  sizePadding,
		"sizeFontSize": sizeFontSize,

		"textTransform": textTransform,
		"iconSpacing":   iconSpacing,
		"iconStacked":   core.BoolVar(iconStacked),
		"iconOnly":      core.BoolVar(iconOnly),
		"iconOnlyPad":   sizePadV,
		"variantGhost":  core.BoolVar(variant == VariantGhost),

		"ghostColor":     contrast,
		"ghostCompact":   core.BoolVar(p.Text == "" && !hasIcon),
		"variantOutline": core.BoolVar(variant == VariantOutline),

		"outlineBorder": outlineBorder,

		"outlineColor": contrast,
		"variantSoft":  core.BoolVar(variant == VariantSoft),

		"softBg": "color-mix(in srgb, " + softAccent + " 12%, transparent)",

		"softColor": softAccent,

		"variantSolid": core.BoolVar(variant == VariantSolid),
		"solidBg":      solidBg,

		"transform": transformValue(p, false),

		"hoverState":   core.BoolVar(hoverState),
		"hoverStateBg": hoverBg,

		"hoverStateColor": p.HoverColor,

		"hoverStateBorder": p.HoverBorderColor,
		"hoverStateShadow": hoverShadowValue,
		"hoverTransform":   hoverTransform,
		"iconShiftOn":      core.BoolVar(iconShiftOn),
		"iconShift":        iconShift,
		"pressJelly":       core.BoolVar(p.PressEffect == "jelly"),
		"magnetic":         core.BoolVar(p.Magnetic),
		"springBouncy":     core.SpringBouncyCurve,
		"blockDesktop":     core.BoolVar(p.Block.Desktop),
		"blockTablet":      core.BoolVar(p.Block.Tablet),
		"blockMobile":      core.BoolVar(p.Block.Mobile),
	}
	if err := core.ApplyComponentCSSTmpl(b, sel, buttonCSS, vars); err != nil {

		core.ReportCSSCompileFailure("button", err)
		return
	}
	if delay != "" {
		// 仅在允许动效时延迟。公共交互会在本地层写 transition 简写，
		// 提高实例选择器的优先级，避免后编译的简写将延迟清零。
		values := delay
		if p.Magnetic || p.PressEffect == "jelly" {
			// 磁吸的 translate 和回弹的 transform 始终即时响应。
			values = "0ms" + strings.Repeat(", "+delay, 4)
		}
		rules := sel + sel + " { transition-delay: " + values + "; }"
		if iconShiftOn {
			rules += "\n" + sel + " .bt-icon-shift { transition-delay: " + delay + "; }"
		}
		b.AddRule(core.CSSRule{Kind: core.CSSKindLocalDesktop, Rule: "@media (prefers-reduced-motion: no-preference) {\n" + rules + "\n}"})
	}
}

func transformValue(p *Props, hover bool) string {
	rotate, tx, ty, scale, skewX, skewY := p.Rotate, p.TranslateX, p.TranslateY, p.Scale, p.SkewX, p.SkewY
	flipX, flipY := p.FlipX, p.FlipY
	if hover {
		if p.HoverRotate == "" && p.HoverTranslateX == "" && p.HoverTranslateY == "" &&
			p.HoverScale == "" && p.HoverSkewX == "" && p.HoverSkewY == "" && p.HoverLift == "" {
			return ""
		}
		if p.HoverRotate != "" {
			rotate = p.HoverRotate
		}
		if p.HoverTranslateX != "" {
			tx = p.HoverTranslateX
		}
		if p.HoverTranslateY != "" {
			ty = p.HoverTranslateY
		} else if p.HoverLift != "" {
			ty = p.HoverLift
		}
		if p.HoverScale != "" {
			scale = p.HoverScale
		}
		if p.HoverSkewX != "" {
			skewX = p.HoverSkewX
		}
		if p.HoverSkewY != "" {
			skewY = p.HoverSkewY
		}
	}
	var parts []string
	if rotate != "" {
		parts = append(parts, "rotate("+rotate+")")
	}
	if tx != "" || ty != "" {
		x, y := tx, ty
		if x == "" {
			x = "0"
		}
		if y == "" {
			y = "0"
		}
		parts = append(parts, "translate("+x+", "+y+")")
	}
	if scale != "" {
		parts = append(parts, "scale("+scale+")")
	}
	if skewX != "" || skewY != "" {
		x, y := skewX, skewY
		if x == "" {
			x = "0"
		}
		if y == "" {
			y = "0"
		}
		parts = append(parts, "skew("+x+", "+y+")")
	}
	if flipX {
		parts = append(parts, "scaleX(-1)")
	}
	if flipY {
		parts = append(parts, "scaleY(-1)")
	}
	return strings.Join(parts, " ")
}

func isSafeURL(s string) bool {
	if len(s) > 500 {
		return false
	}
	for _, r := range s {
		if !(r >= 'A' && r <= 'Z' || r >= 'a' && r <= 'z' || r >= '0' && r <= '9' ||
			strings.ContainsRune("./:?=&%~#+_@-", r)) {
			return false
		}
	}
	return strings.HasPrefix(s, "http://") || strings.HasPrefix(s, "https://")
}

func init() {
	core.Register(Widget, nodeViewOf)
	core.RegisterTemplate("button", buttonTemplate)
	core.RegisterEnhanceBlock(core.EnhanceBlock{
		Fns:           []string{"initMagneticButtons"},
		Feats:         []string{"data-magnetic"},
		Source:        enhanceJS,
		DeferViewport: true,
	})
}

//go:embed button.html
var buttonTemplate string

//go:embed assets/enhance.js
var enhanceJS string
