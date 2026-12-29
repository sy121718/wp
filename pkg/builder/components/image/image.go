package image

import (
	_ "embed"
	"fmt"
	json "go_wp/pkg/jsonx"
	"regexp"
	"strings"

	"go_wp/pkg/builder/core"
)

const Type = "core.image"

type Responsive struct {
	Desktop string `json:"desktop,omitempty"`
	Tablet  string `json:"tablet,omitempty"`
	Mobile  string `json:"mobile,omitempty"`
}

// Sources 三端图片地址：桌面是默认与回退，平板/手机各一张可选的替代图。
// 旧文档把 src 写成单个字符串（只有桌面一张图），反序列化时归一到 Desktop，
// 存量文档零迁移；新文档一律写三端对象。
// 三端都不登记 ct：编辑器用响应式选图字段（props.src.<device>）手写渲染，
// 通用 media 控件只认扁平字符串路径，登记了只会多出一个重复入口。
type Sources struct {
	Desktop string `json:"desktop,omitempty" l10n:"-"`
	Tablet  string `json:"tablet,omitempty" l10n:"-"`
	Mobile  string `json:"mobile,omitempty" l10n:"-"`
}

func (s *Sources) UnmarshalJSON(data []byte) error {
	raw := strings.TrimSpace(string(data))
	if raw == "" || raw == "null" {
		return nil
	}
	if raw[0] == '"' {
		var v string
		if err := json.Unmarshal(data, &v); err != nil {
			return err
		}
		s.Desktop = v
		return nil
	}
	type plain Sources
	var p plain
	if err := json.Unmarshal(data, &p); err != nil {
		return err
	}
	*s = Sources(p)
	return nil
}

// Configured 报告是否设置了任意一端。
func (s Sources) Configured() bool {
	return strings.TrimSpace(s.Desktop) != "" ||
		strings.TrimSpace(s.Tablet) != "" ||
		strings.TrimSpace(s.Mobile) != ""
}

// Base 返回兜底图：桌面优先，其次平板、手机。
// 作者只设了窄屏图时，宽屏也不至于空白。
func (s Sources) Base() string {
	for _, v := range []string{s.Desktop, s.Tablet, s.Mobile} {
		if strings.TrimSpace(v) != "" {
			return v
		}
	}
	return ""
}

type Align struct {
	Desktop string `json:"desktop,omitempty" l10n:"-"`
	Tablet  string `json:"tablet,omitempty" l10n:"-"`
	Mobile  string `json:"mobile,omitempty" l10n:"-"`
}

type Filters struct {
	Brightness int `json:"brightness,omitempty" ct:"slider,min=0,max=100,sec=style,label=亮度(%)"`
	Contrast   int `json:"contrast,omitempty" ct:"slider,min=0,max=100,sec=style,label=对比度(%)"`
	Saturation int `json:"saturation,omitempty" ct:"slider,min=0,max=100,sec=style,label=饱和度(%)"`
	Grayscale  int `json:"grayscale,omitempty" ct:"slider,min=0,max=100,sec=style,label=灰阶(%)"`
	Blur       int `json:"blur,omitempty" ct:"slider,min=0,max=100,sec=style,label=模糊度"`
}

type Hover struct {
	Scale string `json:"scale,omitempty" ct:"safe,maxlen=20,sec=style,label=悬停缩放比例,placeholder=如 1.05" l10n:"-"`

	RestoreColor bool `json:"restoreColor,omitempty" ct:"bool,sec=style,label=悬停恢复原色"`

	Duration string `json:"duration,omitempty" ct:"dimension,maxlen=20,sec=style,label=悬停过渡时长,placeholder=300ms" l10n:"-"`
}

type Binding struct {
	Field    string `json:"field,omitempty" ct:"bindingfield,maxlen=60,sec=content,label=内容字段" l10n:"-"`
	Fallback string `json:"fallback,omitempty" ct:"media,maxlen=500,sec=content,label=空值回退图片" l10n:"-"`
}

type AltBinding struct {
	Field    string `json:"field,omitempty" ct:"bindingfield,maxlen=60,sec=content,label=alt 字段" l10n:"-"`
	Fallback string `json:"fallback,omitempty" ct:"string,maxlen=500,sec=content,label=alt 回退文案" l10n:"-"`
}

type Props struct {
	// 图片地址：三端各一张（桌面为默认与回退），经 mediaControl 自动挂载三端选图控件。
	Src Sources `json:"src,omitempty" ct:"media,sec=content,label=图片"`

	Alt string `json:"alt,omitempty" ct:"string,maxlen=500,sec=content,label=替代文字" l10n:"plain"`

	Title string `json:"title,omitempty" ct:"string,maxlen=500,sec=content,label=标题" l10n:"plain,maxRunes=500"`

	Caption   string `json:"caption,omitempty" ct:"text,maxlen=500,sec=content,label=图注" l10n:"text,maxRunes=500"`
	ObjectFit string `json:"objectFit,omitempty" ct:"select,cover=铺满裁剪,contain=完整包含,fill=拉伸,default=cover,sec=style,label=填充方式" l10n:"-"`

	ObjectPosition string `json:"objectPosition,omitempty" ct:"safe,maxlen=40,sec=style,label=对象定位" l10n:"-"`
	Align          Align  `json:"align,omitempty" ct:"ralign,sec=layout,label=对齐"`
	// 自定义大小：宽度与最大宽度带单位（% / px / rem），高度走三端尺寸。
	// 三者与宽高比同在一组 —— 作者调「图片多大」时只在这一个地方看。

	BorderRadius string `json:"borderRadius,omitempty" ct:"safe,maxlen=30,sec=style,label=圆角" l10n:"-"`

	Filters Filters `json:"filters,omitempty" ct:"group"`
	Hover   Hover   `json:"hover,omitempty" ct:"group"`
	BlurUp  bool    `json:"blurUp,omitempty" ct:"bool,sec=style,label=模糊渐显过渡"`

	Loading       string `json:"loading,omitempty" ct:"select,=默认（继承主题）,on=开启懒加载,off=关闭懒加载,lazy=懒加载（旧）,eager=立即加载（旧）,default=,sec=content,label=图片加载" l10n:"-"`
	FetchPriority string `json:"fetchPriority,omitempty" ct:"select,=自动,high=高优先,low=低优先,default=,sec=content,label=加载优先级" l10n:"-"`
	ClickAction   string `json:"clickAction,omitempty" ct:"select,none=无,link=打开链接,lightbox=灯箱放大,default=none,sec=content,label=点击动作" l10n:"-"`
	// 链接三件套只在「点击动作 = 打开链接」时出现：其余动作下填了也不生效，
	// 摆在「内容」里只会让作者以为图片有链接。
	Link       string `json:"link,omitempty" ct:"url,sec=content,label=链接地址,showif=clickAction:link" l10n:"-"`
	LinkTarget string `json:"linkTarget,omitempty" ct:"select,blank=新窗口,self=当前窗口,default=self,sec=content,label=打开方式,showif=clickAction:link" l10n:"-"`
	LinkRel    string `json:"linkRel,omitempty" ct:"select,nofollow=加 nofollow,none=默认,default=none,sec=content,label=链接关系,showif=clickAction:link" l10n:"-"`

	Binding *Binding `json:"binding,omitempty" ct:"group"`

	AltBinding *AltBinding `json:"altBinding,omitempty" ct:"group"`

	Advanced core.AdvancedProps `json:"advanced" ct:"group"`
}

var Widget = core.Atom[Props]{
	Spec: core.AtomSpec[Props]{
		DisplayName:     "图片",
		Hint:            "外部图片",
		PaletteCategory: core.PaletteCategoryBasic,
		DefaultProps: map[string]any{
			"src":       map[string]any{"desktop": "https://placehold.co/1200x800/png"},
			"alt":       "图片占位符",
			"objectFit": "cover",
			"advanced":  map[string]any{"width": map[string]any{"desktop": "100%"}},
		},
		TypeName:    Type,
		ContentKeys: []string{"src", "alt"},

		ValidateExtra: validateExtra,
	},
}

func validateExtra(p *Props, nodeID string) (err error) {
	for bp, a := range map[string]string{"desktop": p.Align.Desktop, "tablet": p.Align.Tablet, "mobile": p.Align.Mobile} {
		if a != "" && a != "left" && a != "center" && a != "right" {
			return fmt.Errorf("无效的 %s 端对齐: %q", bp, a)
		}
	}
	for _, f := range []struct {
		name  string
		value int
	}{
		{"亮度", p.Filters.Brightness}, {"对比度", p.Filters.Contrast},
		{"饱和度", p.Filters.Saturation}, {"灰阶", p.Filters.Grayscale}, {"模糊", p.Filters.Blur},
	} {
		if f.value != 0 && f.value < 1 || f.value > 100 {
			return fmt.Errorf("%s必须在 1~100 之间: %d", f.name, f.value)
		}
	}
	if p.Hover.Scale != "" && !core.IsSafeCSSValue(p.Hover.Scale) {
		return fmt.Errorf("无效的缩放值: %q", p.Hover.Scale)
	}
	if p.Hover.Duration != "" && !core.IsSafeCSSValue(p.Hover.Duration) {
		return fmt.Errorf("无效的过渡时长: %q", p.Hover.Duration)
	}
	if p.Binding != nil && p.Binding.Field != "" && !fieldPathRe.MatchString(p.Binding.Field) {
		return fmt.Errorf("无效的绑定字段路径: %q", p.Binding.Field)
	}
	if !p.Src.Configured() && (p.Binding == nil || p.Binding.Field == "") {
		return fmt.Errorf("%w: 必须提供图片地址或 CMS 绑定", core.ErrIncompleteNode)
	}
	return nil
}

var fieldPathRe = regexp.MustCompile(`^[a-z][a-z0-9_]*\.[a-zA-Z][a-zA-Z0-9_]*$`)

//go:embed image.css
var imageCSS string

//go:embed assets/enhance.js
var enhanceJS string

// 变换的裁切范围只包括主图。普通图片保留原来的布局和直接子元素。
func (p *Props) needsMediaFrame() bool {
	switch p.Advanced.Interaction.HoverEffect {
	case "img-zoom", "img-zoom-out", "img-rotate", "img-flip":
		return true
	}
	return p.Hover.Scale != "" || p.BlurUp
}

func compileCSS(id string, p *Props, b *core.CSSBuckets) {
	sel := "." + core.NodeClass(id)

	alignOf := func(a string) string {
		switch a {
		case "left":
			return "margin-left: 0; margin-right: auto"
		case "center":
			return "margin-left: auto; margin-right: auto"
		case "right":
			return "margin-left: auto; margin-right: 0"
		}
		return ""
	}

	// 填充方式：cover 必须显式写出来。浏览器的 CSS 默认值是 fill（拉伸），
	// 早先「cover 就不输出」的写法让「铺满裁剪」实际渲染成拉伸 —— 真正生效的是默认值。
	// 只有 fill 与默认值一致，可以省略；空值按组件默认（cover）处理。
	var objectFit string
	switch p.ObjectFit {
	case "fill":
		objectFit = "fill"
	case "contain":
		objectFit = "contain"
	default:
		objectFit = "cover"
	}
	var hoverScale, hoverFilter string
	if p.Hover.Scale != "" {
		hoverScale = "scale(" + p.Hover.Scale + ")"
	}
	if p.Hover.RestoreColor {
		hoverFilter = "none"
	}

	// 自由文本的 CSS 值一律过白名单：组件样式整块 panic 会拖垮整篇文档的构建，
	// 一个手填的 width 不值得这个代价。
	safeVal := func(v string) string {
		if v != "" && core.IsSafeCSSValue(v) {
			return v
		}
		return ""
	}

	vars := map[string]string{
		"object_fit":      objectFit,
		"object_position": safeVal(p.ObjectPosition),
		"align_desktop":   alignOf(p.Align.Desktop),
		"align_tablet":    alignOf(p.Align.Tablet),
		"align_mobile":    alignOf(p.Align.Mobile),
		"border_radius":   safeVal(p.BorderRadius),
		"filter":          filterDecls(p.Filters),
		"media_frame":     core.BoolVar(p.needsMediaFrame()),
		"hover_on":        core.BoolVar(hoverScale != "" || hoverFilter != ""),
		"hover_scale":     hoverScale,
		"hover_filter":    hoverFilter,
		"blur_up":         core.BoolVar(p.BlurUp),
		"has_lightbox":    core.BoolVar(p.ClickAction == "lightbox"),
		"has_figure":      core.BoolVar(strings.TrimSpace(p.Caption) != ""),
	}
	if err := core.ApplyComponentCSSTmpl(b, sel, imageCSS, vars); err != nil {
		core.ReportCSSCompileFailure("image", err)
	}
	if p.needsMediaFrame() {
		// 通用图片交互按后代 img 输出在局部层。灯箱不跟随缩略图缩放，减少动态效果时保留原图尺寸。
		if p.ClickAction == "lightbox" {
			b.AddLocal(core.BreakpointDesktop, sel+" dialog.sky-lightbox img", []string{"transform: none", "transition: none"})
		}
		b.AddLocalReducedMotion(sel+" .sky-image-frame .sky-image-media", []string{"transform: none", "transition: none", "animation: none"})
	}
}

func filterDecls(f Filters) string {
	fv := func(name string, v int, zeroIsNone bool) string {
		if v == 0 || (v == 100 && zeroIsNone) {
			return ""
		}
		if name == "blur" {
			return fmt.Sprintf("blur(%dpx)", v/10)
		}
		return fmt.Sprintf("%s(%d%%)", name, v)
	}
	var parts []string
	for _, decl := range []string{
		fv("brightness", f.Brightness, true),
		fv("contrast", f.Contrast, true),
		fv("saturate", f.Saturation, true),
		fv("grayscale", f.Grayscale, false),
		fv("blur", f.Blur, true),
	} {
		if decl != "" {
			parts = append(parts, decl)
		}
	}
	if len(parts) == 0 {
		return ""
	}
	return core.CSSDecl("filter", strings.Join(parts, " "))
}

func (h Hover) DurationOr(d string) string {
	if h.Duration == "" {
		return d
	}
	return h.Duration
}

func init() {
	core.Register(Widget, nodeViewOf, core.MotionParts{"image": "sky-image-media"})
	core.RegisterTemplate("image", imageTemplate)
	core.RegisterEnhanceBlock(core.EnhanceBlock{
		Fns:           []string{"initImageLightboxes"},
		Feats:         []string{"data-sky-lightbox-open"},
		Source:        enhanceJS,
		DeferViewport: true,
	})
}

//go:embed image.html
var imageTemplate string
