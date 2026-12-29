// Package imagecarousel 提供「图片轮播」——媒体专用轮播：几张图，每张可配标题/
// 副标题/按钮/链接。通用轮播（core.slider）仍是任意组件的容器，两者并存。
//
// **不复用 core.slider 的滚动脚本**：本组件要支持「一次切换几张」（SlidesToScroll），
// 页数、圆点数与落位都按步长计算，共用脚本的「索引 = 屏」模型表达不了这个分页语义。
// 因此这里注册自己的 enhance block（Feats: data-imgcarousel），10 档效果全部由
// enhance.ts 管理；slide 档走横向滚动容器，其余 9 档走绝对叠层 + CSS 过渡。
package imagecarousel

import (
	_ "embed"
	"fmt"
	"net/url"
	"strconv"
	"strings"

	"go_wp/pkg/builder/core"
	json "go_wp/pkg/jsonx"
)

const Type = "core.imagecarousel"

// 图注位置。none 只出图，不给文字留位。
const (
	CaptionNone    = "none"
	CaptionOverlay = "overlay"
	CaptionBelow   = "below"
)

// 箭头形态 / 位置、圆点形态：与 core.slider 同一套取值域，见 slider.go 的同名常量。
const (
	ArrowSolid   = "solid"
	ArrowSquare  = "square"
	ArrowGhost   = "ghost"
	ArrowOutline = "outline"
)

const (
	ArrowInside  = "inside"
	ArrowOutside = "outside"
)

const (
	DotShapeRound = "dot"
	DotShapeBar   = "bar"
	DotShapeWorm  = "worm"
)

// 切换效果。slide 之外全部是「第几张」的状态切换，位移交给 CSS。
const (
	EffectSlide     = "slide"     // 横向平移（滚动容器，保留原生手势）
	EffectFade      = "fade"      // 淡入淡出
	EffectZoom      = "zoom"      // 缩放淡入
	EffectCube      = "cube"      // 3D 立方体
	EffectFlip      = "flip"      // 立体翻转
	EffectCoverflow = "coverflow" // 封面流
	EffectParallax  = "parallax"  // 视差
	EffectStack     = "stack"     // 卡片堆叠
	EffectIris      = "iris"      // 圆形揭示
	EffectBlinds    = "blinds"    // 百叶窗
)

// effectStackedOnly 标记「单张卡片的 3D 位移」类效果。
//
// 兼容矩阵（行为正确性的关键，测试逐条守）：
//   - A 类（slide / fade / zoom / iris / blinds）按「页」切换：一页最多 PerView 张，
//     一次推进 SlidesToScroll 张；PerView=3 + step=1 是逐张推进的滑动窗口，
//     step=3 是整页翻。fade 等过渡作用于整页，不是单张。
//   - B 类（cube / flip / coverflow / stack / parallax）只能是单张：多张同屏时
//     每张都在做自己的 3D 位移，视觉必然错乱。所以 PerView>1（任一端）时
//     渲染按 slide 处理 —— 用户选的值不动，只改渲染行为。
func effectStackedOnly(e string) bool {
	switch e {
	case EffectCube, EffectFlip, EffectCoverflow, EffectStack, EffectParallax:
		return true
	}
	return false
}

// effectOf 归一效果名：空值按默认 slide。
func effectOf(p *Props) string {
	if p.Effect == "" {
		return EffectSlide
	}
	return p.Effect
}

// clampPerView 把每屏张数收进 1~6；0 表示「该端沿用上一档」，由调用方解析。
func clampPerView(n int) int {
	if n < 0 {
		return 1
	}
	if n > 6 {
		return 6
	}
	return n
}

// resolvePerView 解析三端每屏张数：未设（0）的一端沿用上一档，桌面上限兜底 1。
// 返回值同时给 CSS 变量、分页计算与「是否必须降级」判定用。
func resolvePerView(p *Props) (desktop, tablet, mobile, max int) {
	desktop = clampPerView(p.PerView.Desktop)
	if desktop == 0 {
		desktop = 1
	}
	tablet = clampPerView(p.PerView.Tablet)
	if tablet == 0 {
		tablet = desktop
	}
	mobile = clampPerView(p.PerView.Mobile)
	if mobile == 0 {
		mobile = tablet
	}
	max = desktop
	if tablet > max {
		max = tablet
	}
	if mobile > max {
		max = mobile
	}
	return desktop, tablet, mobile, max
}

// slidesToScroll 归一「一次切换几张」，与每屏张数无关地限制在 1~6。
func slidesToScroll(p *Props) int {
	if p.SlidesToScroll < 1 {
		return 1
	}
	if p.SlidesToScroll > 6 {
		return 6
	}
	return p.SlidesToScroll
}

// presetRatios 把面板选项翻译成 CSS aspect-ratio 值；original 留空即整条声明省略，
// 图片按自身比例排布（与 core.gallery 的取值域一致，作者不必背两套比例名）。
var presetRatios = map[string]string{
	"original": "",
	"1:1":      "1 / 1",
	"4:3":      "4 / 3",
	"16:9":     "16 / 9",
	"3:2":      "3 / 2",
}

type Item struct {
	ID string `json:"id,omitempty" l10n:"-"`

	URL string `json:"url,omitempty" ct:"media" l10n:"-"`

	MobileURL string `json:"mobileUrl,omitempty" ct:"media" l10n:"-"`

	Alt string `json:"alt,omitempty" l10n:"plain"`

	Title string `json:"title,omitempty" l10n:"plain"`

	Subtitle string `json:"subtitle,omitempty" l10n:"plain"`

	Link string `json:"link,omitempty" l10n:"-"`

	LinkTarget string `json:"linkTarget,omitempty" l10n:"-"`

	ButtonText string `json:"buttonText,omitempty" l10n:"-"`
}

// 通用存储地址处理会把 //host 转成 https。轮播先校验作者输入，避免
// srcset 中的候选地址在归一化后才被识别为合法媒体。
func (it *Item) UnmarshalJSON(data []byte) error {
	type plain Item
	var value plain
	if err := json.Unmarshal(data, &value); err != nil {
		return err
	}
	for _, raw := range []string{value.URL, value.MobileURL} {
		if raw != "" && (!core.IsSafeMediaURL(raw) || strings.Contains(raw, ",")) {
			return fmt.Errorf("图片轮播媒体地址无效")
		}
	}
	*it = Item(value)
	return nil
}

type PerView struct {
	Desktop int `json:"desktop,omitempty" ct:"int,min=0,max=6,sec=layout,label=桌面端每屏张数"`

	Tablet int `json:"tablet,omitempty" ct:"int,min=0,max=6,sec=layout,label=平板端每屏张数"`

	Mobile int `json:"mobile,omitempty" ct:"int,min=0,max=6,sec=layout,label=移动端每屏张数"`
}

type Props struct {
	// ItemsField 指向当前实体的图集字段（如 product.images）：填了就按字段渲染，
	// 手填 Items 只作编辑器里的占位预览。
	ItemsField string `json:"itemsField,omitempty" ct:"text,maxlen=64,sec=content,label=图集字段,help=填 product.images 这类字段路径时按当前实体图集渲染；留空用手填图片。" l10n:"-"`

	// Items 是用户内容，没有 ct tag：切片结构体不在 parseControls 的展开范围里
	// （它只展开结构体与 ct:"group"），控件由专用面板渲染 —— 与 core.gallery 的
	// items 同一处境。DefaultProps 给三张占位图，拖进画布即可看到效果。
	Items []Item `json:"items,omitempty"`

	PerView PerView `json:"perView" ct:"group"`

	// Effect 是切换效果。多张同屏时 cube/flip/coverflow/stack/parallax 会降级成平移，
	// 见 effectStackedOnly 的兼容矩阵说明。
	Effect string `json:"effect,omitempty" ct:"select,slide=平移,fade=淡入淡出,zoom=缩放淡入,cube=3D 立方体,flip=立体翻转,coverflow=封面流,parallax=视差,stack=卡片堆叠,iris=圆形揭示,blinds=百叶窗,default=slide,sec=content,label=切换效果,help=立方体/翻转/封面流/视差/卡片堆叠只在每屏一张时生效，多张时按平移处理。" l10n:"-"`

	// SlidesToScroll 是一次切换几张：与 PerView 配合决定翻页粒度。
	SlidesToScroll int `json:"slidesToScroll,omitempty" ct:"slider,min=1,max=6,default=1,sec=content,label=一次切换几张,help=配合「每屏张数」：每屏 3 张、一次切 1 张是逐张推进；一次切 3 张是整页翻。"`

	// Autoplay 单位是秒：enhance.js 读 data-autoplay 后乘 1000 才交给 setInterval，
	// 与 core.slider 同一口径（gallery 的 interval 是毫秒，两者不同源，不要混填）。
	Autoplay float64 `json:"autoplay,omitempty" ct:"number,sec=content,label=自动播放间隔(秒)"`

	ShowArrows bool `json:"showArrows,omitempty" ct:"bool,sec=content,label=显示箭头"`

	ShowDots bool `json:"showDots,omitempty" ct:"bool,sec=content,label=显示圆点"`

	Loop bool `json:"loop,omitempty" ct:"bool,sec=content,label=循环播放"`

	Gap string `json:"gap,omitempty" ct:"dimension,maxlen=20,sec=content,label=间距" l10n:"-"`

	AspectRatio string `json:"aspectRatio,omitempty" ct:"select,original=原图,1:1=1:1,4:3=4:3,16:9=16:9,3:2=3:2,default=16:9,sec=style,label=宽高比" l10n:"-"`

	ObjectFit string `json:"objectFit,omitempty" ct:"select,cover=铺满裁剪,contain=完整包含,fill=拉伸填满,default=cover,sec=style,label=填充方式" l10n:"-"`

	Radius string `json:"radius,omitempty" ct:"dimension,maxlen=30,sec=style,label=圆角" l10n:"-"`

	CaptionMode string `json:"captionMode,omitempty" ct:"select,none=不显示,overlay=压在图上,below=图片下方,default=overlay,sec=style,label=图注位置" l10n:"-"`

	CaptionAlign string `json:"captionAlign,omitempty" ct:"select,left=左对齐,center=居中,default=left,sec=style,label=图注对齐" l10n:"-"`

	OverlayColor string `json:"overlayColor,omitempty" ct:"color,maxlen=100,sec=style,label=遮罩颜色" l10n:"-"`

	// 箭头与圆点样式：与 core.slider 完全同形的一组字段，变量名也统一用
	// --sky-slider-*（三个轮播共享同一套声明，以后抽公共时不用改数据）。
	// 零值一律视为「未设置」：对应声明整条省略，由消费端 var() 的第二个参数兜底，
	// 因此 Palette().DefaultProps 不写这些键 —— 默认值只有一处来源。
	ArrowSize int `json:"arrowSize,omitempty" ct:"slider,min=8,max=80,default=40,sec=arrow,label=箭头尺寸(px)"`

	ArrowStyle string `json:"arrowStyle,omitempty" ct:"select,solid=实心圆,square=方形,ghost=纯图标,outline=描边,default=solid,sec=arrow,label=箭头样式" l10n:"-"`

	ArrowBg string `json:"arrowBg,omitempty" ct:"color,maxlen=100,sec=arrow,label=箭头底色" l10n:"-"`

	ArrowColor string `json:"arrowColor,omitempty" ct:"color,maxlen=100,sec=arrow,label=箭头颜色" l10n:"-"`

	ArrowRadius int `json:"arrowRadius,omitempty" ct:"slider,min=0,max=50,default=50,sec=arrow,label=箭头圆角(%)"`

	ArrowPosition string `json:"arrowPosition,omitempty" ct:"select,inside=压在图上,outside=容器外两侧,default=inside,sec=arrow,label=箭头位置" l10n:"-"`

	// 箭头图标：空值沿用 chevron-left / chevron-right（存量文档产物不变），
	// 非空必须命中内置图标库（ValidateSelf 校验）。
	ArrowPrevIcon string `json:"arrowPrevIcon,omitempty" ct:"icon,sec=arrow,label=上一张图标" l10n:"-"`

	ArrowNextIcon string `json:"arrowNextIcon,omitempty" ct:"icon,sec=arrow,label=下一张图标" l10n:"-"`

	DotStyle string `json:"dotStyle,omitempty" ct:"select,dot=圆点,bar=短横线,worm=蠕虫伸缩点,default=dot,sec=dot,label=圆点样式" l10n:"-"`

	DotSize int `json:"dotSize,omitempty" ct:"slider,min=4,max=16,default=8,sec=dot,label=圆点尺寸(px)"`

	DotColor string `json:"dotColor,omitempty" ct:"color,maxlen=100,sec=dot,label=圆点颜色" l10n:"-"`

	DotActiveColor string `json:"dotActiveColor,omitempty" ct:"color,maxlen=100,sec=dot,label=圆点选中颜色" l10n:"-"`

	DotGap int `json:"dotGap,omitempty" ct:"slider,min=2,max=24,default=8,sec=dot,label=圆点间距(px)"`

	// 圆点图标：空值保留 DotStyle 的形状；非空每颗圆点渲染这个 svg（currentColor 跟随配色）。
	DotIcon string `json:"dotIcon,omitempty" ct:"icon,sec=dot,label=圆点图标" l10n:"-"`

	Advanced core.AdvancedProps `json:"advanced" ct:"group"`
}

var Widget = core.Atom[Props]{
	Spec: core.AtomSpec[Props]{
		TypeName:        Type,
		DisplayName:     "图片轮播",
		Hint:            "多图滑动（标题/链接）",
		PaletteCategory: core.PaletteCategoryBasic,
		DefaultProps: map[string]any{
			"items": []any{
				map[string]any{
					"url":      "https://placehold.co/1600x900/png?text=1",
					"alt":      "轮播图 1",
					"title":    "第一张标题",
					"subtitle": "一句话副标题",
				},
				map[string]any{
					"url":   "https://placehold.co/1600x900/png?text=2",
					"alt":   "轮播图 2",
					"title": "第二张标题",
				},
				map[string]any{
					"url":   "https://placehold.co/1600x900/png?text=3",
					"alt":   "轮播图 3",
					"title": "第三张标题",
				},
			},
			"perView": map[string]any{
				"desktop": 1,
			},
			"effect":         EffectSlide,
			"slidesToScroll": 1,
			"autoplay":       0,
			"showArrows":     true,
			"showDots":       true,
			"aspectRatio":    "16:9",
			"objectFit":      "cover",
			"captionMode":    CaptionOverlay,
			"captionAlign":   "left",
			"overlayColor":   "rgba(0,0,0,0.55)",
		},
		ContentKeys:   []string{"items"},
		ValidateExtra: validateExtra,
	},
}

func validateExtra(p *Props, nodeID string) error {
	if len(p.Items) == 0 {
		return fmt.Errorf("%w: 图片轮播至少需要一张图片", core.ErrIncompleteNode)
	}

	for i := range p.Items {
		it := &p.Items[i]
		n := i + 1

		if !validImage(it.URL) {
			return fmt.Errorf("第 %d 张图片地址无效: %q", n, it.URL)
		}
		if it.MobileURL != "" && !validImage(it.MobileURL) {
			return fmt.Errorf("第 %d 张手机图片地址无效", n)
		}
		if it.Link != "" && !isSafeURL(it.Link) {
			return fmt.Errorf("第 %d 张图片链接无效: %q", n, it.Link)
		}
		if it.LinkTarget != "" && it.LinkTarget != "_blank" {
			return fmt.Errorf("第 %d 张图片的打开方式无效: %q（只能是当前窗口或新窗口）", n, it.LinkTarget)
		}
		// 切片字段没有 ct 声明，长度上限在这里兜住 —— 与上面 Props 里声明的 maxlen 对齐。
		for _, f := range []struct {
			name string
			val  string
			max  int
		}{
			{"替代文字", it.Alt, 200},
			{"标题", it.Title, 120},
			{"副标题", it.Subtitle, 200},
			{"按钮文字", it.ButtonText, 40},
		} {
			if len([]rune(f.val)) > f.max {
				return fmt.Errorf("第 %d 张图片的%s过长（上限 %d 字符）", n, f.name, f.max)
			}
		}
	}

	for _, bp := range []struct {
		name string
		n    int
	}{
		{"桌面端", p.PerView.Desktop},
		{"平板端", p.PerView.Tablet},
		{"移动端", p.PerView.Mobile},
	} {
		if bp.n < 0 || bp.n > 6 {
			return fmt.Errorf("%s每屏张数需在 0~6 之间: %d", bp.name, bp.n)
		}
	}

	if p.Autoplay != 0 && (p.Autoplay < 1 || p.Autoplay > 60) {
		return fmt.Errorf("自动播放间隔需为 0（关闭）或 1~60 秒: %v", p.Autoplay)
	}

	if p.SlidesToScroll < 0 || p.SlidesToScroll > 6 {
		return fmt.Errorf("一次切换张数需在 1~6 之间: %d", p.SlidesToScroll)
	}
	switch p.Effect {
	case "", EffectSlide, EffectFade, EffectZoom, EffectCube, EffectFlip,
		EffectCoverflow, EffectParallax, EffectStack, EffectIris, EffectBlinds:
	default:
		return fmt.Errorf("无效的切换效果: %q", p.Effect)
	}

	// 空串是零值（未设置），按「原图比例」处理；非法值必须拒绝。
	switch p.AspectRatio {
	case "", "original", "1:1", "4:3", "16:9", "3:2":
	default:
		return fmt.Errorf("无效的宽高比: %q", p.AspectRatio)
	}
	switch p.ObjectFit {
	case "", "cover", "contain", "fill":
	default:
		return fmt.Errorf("无效的填充方式: %q", p.ObjectFit)
	}
	switch p.CaptionMode {
	case "", CaptionNone, CaptionOverlay, CaptionBelow:
	default:
		return fmt.Errorf("无效的图注位置: %q", p.CaptionMode)
	}
	switch p.CaptionAlign {
	case "", "left", "center":
	default:
		return fmt.Errorf("无效的图注对齐: %q", p.CaptionAlign)
	}

	for _, v := range []struct{ name, val string }{
		{"间距", p.Gap},
		{"圆角", p.Radius},
		{"遮罩颜色", p.OverlayColor},
		{"箭头底色", p.ArrowBg},
		{"箭头颜色", p.ArrowColor},
		{"圆点颜色", p.DotColor},
		{"圆点选中颜色", p.DotActiveColor},
	} {
		if v.val != "" && !core.IsSafeCSSValue(v.val) {
			return fmt.Errorf("无效的%s: %q", v.name, v.val)
		}
	}

	// 箭头/圆点样式：与 core.slider 同一套范围与枚举，零值表示未设置。
	if p.ArrowSize != 0 && (p.ArrowSize < 8 || p.ArrowSize > 80) {
		return fmt.Errorf("箭头尺寸需在 8~80 之间: %d", p.ArrowSize)
	}
	if err := core.RequireIconNames(nodeID, "arrowPrevIcon", p.ArrowPrevIcon, "arrowNextIcon", p.ArrowNextIcon, "dotIcon", p.DotIcon); err != nil {
		return err
	}
	switch p.ArrowStyle {
	case "", ArrowSolid, ArrowSquare, ArrowGhost, ArrowOutline:
	default:
		return fmt.Errorf("箭头样式只支持 solid / square / ghost / outline: %q", p.ArrowStyle)
	}
	switch p.ArrowPosition {
	case "", ArrowInside, ArrowOutside:
	default:
		return fmt.Errorf("箭头位置只支持 inside / outside: %q", p.ArrowPosition)
	}
	if p.ArrowRadius < 0 || p.ArrowRadius > 50 {
		return fmt.Errorf("箭头圆角需在 0~50 之间: %d", p.ArrowRadius)
	}
	switch p.DotStyle {
	case "", DotShapeRound, DotShapeBar, DotShapeWorm:
	default:
		return fmt.Errorf("圆点样式只支持 dot / bar / worm: %q", p.DotStyle)
	}
	if p.DotSize != 0 && (p.DotSize < 4 || p.DotSize > 16) {
		return fmt.Errorf("圆点尺寸需在 4~16 之间: %d", p.DotSize)
	}
	if p.DotGap != 0 && (p.DotGap < 2 || p.DotGap > 24) {
		return fmt.Errorf("圆点间距需在 2~24 之间: %d", p.DotGap)
	}
	return nil
}

// pxOrEmpty 把 0 当「未设置」：尺寸类字段的零值不该产出 0px，而应让 CSS 兜底。
func pxOrEmpty(n int) string {
	if n <= 0 {
		return ""
	}
	return strconv.Itoa(n) + "px"
}

// percentOrEmpty 同理，圆角按百分比表达（50% 即正圆）。
// 0 视为「未设置」而不是直角 —— props 里「没填」与「填了 0」无法区分，
// 需要直角就用 ArrowStyle=square。
func percentOrEmpty(n int) string {
	if n <= 0 {
		return ""
	}
	return strconv.Itoa(n) + "%"
}

func arrowStyleOf(v string) string {
	if v == "" {
		return ArrowSolid
	}
	return v
}

func arrowPositionOf(v string) string {
	if v == "" {
		return ArrowInside
	}
	return v
}

func dotStyleOf(v string) string {
	if v == "" {
		return DotShapeRound
	}
	return v
}

//go:embed imagecarousel.html
var imagecarouselTemplate string

//go:embed assets/enhance.js
var enhanceJS string

func init() {
	core.Register(Widget, nodeViewOf, core.MotionParts{"image": "sky-imgcarousel-img", "caption": "sky-imgcarousel-caption", "title": "sky-imgcarousel-title"})
	core.RegisterTemplate("imagecarousel", imagecarouselTemplate)

	// 自有脚本：Feats 只认 data-imgcarousel，与 core.slider 的 data-slider 互不命中，
	// 页面上不会同时注入两套轮播实现。
	core.RegisterEnhanceBlock(core.EnhanceBlock{
		Fns:           []string{"initImageCarousels"},
		Feats:         []string{"data-imgcarousel"},
		Source:        enhanceJS,
		DeferViewport: true,
	})
}

// 单个媒体地址同时用于 img 和 picture 的 srcset，禁止凭据、附加描述符及第二候选。
func validImage(raw string) bool {
	if !core.IsSafeMediaURL(raw) || !isSafeURL(raw) || strings.HasPrefix(raw, "#") {
		return false
	}
	u, err := url.Parse(raw)
	return err == nil && u.User == nil && (strings.HasPrefix(raw, "/") || u.Hostname() != "")
}

// isSafeURL 只放行站内路径与 http(s) 绝对地址，其余字符一律拒绝 ——
// 与 core.gallery 同一判据（作者填的链接会直接进 href）。
func isSafeURL(s string) bool {
	if len(s) > 500 {
		return false
	}
	for _, r := range s {
		ok := r >= 'A' && r <= 'Z' || r >= 'a' && r <= 'z' || r >= '0' && r <= '9' ||
			strings.ContainsRune("./:?=&%~#+_@-", r)
		if !ok {
			return false
		}
	}
	if strings.HasPrefix(s, "#") || strings.HasPrefix(s, "/") ||
		strings.HasPrefix(s, "http://") || strings.HasPrefix(s, "https://") {
		return true
	}
	return false
}
