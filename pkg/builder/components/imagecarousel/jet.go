package imagecarousel

import (
	_ "embed"
	"strconv"
	"strings"

	"go_wp/pkg/builder/core"
)

//go:embed imagecarousel.css
var imageBaseCSS string

//go:embed dots.css
var imageDotsCSS string

var imagecarouselCSS = imageBaseCSS + core.CarouselCSS() + imageDotsCSS

func CompileCSS(id string, p *Props, b *core.CSSBuckets) {
	compileCSS(id, p, b)
}

func compileCSS(id string, p *Props, b *core.CSSBuckets) {
	sel := "." + core.NodeClass(id)

	// 每屏张数只作为 CSS 变量输出：脚本按同一个变量算页数，
	// 响应式断点也只在 CSS 里覆盖一处，两边不会算出两个数。
	desktop, tablet, mobile, maxPV := resolvePerView(p)

	gap := p.Gap
	if gap == "" {
		// 单张全幅轮播（各端每屏 1 张）未显式设间距时贴边不留白；多图同屏默认保留 16px 卡片间距。
		if maxPV <= 1 {
			gap = "0px"
		} else {
			gap = "16px"
		}
	}

	objectFit := p.ObjectFit
	if objectFit == "" {
		objectFit = "cover"
	}
	align := p.CaptionAlign
	if align == "" {
		align = "left"
	}
	captionMode := p.CaptionMode
	if captionMode == "" {
		captionMode = CaptionOverlay
	}
	overlay := p.OverlayColor
	if overlay == "" {
		overlay = "rgba(0,0,0,0.55)"
	}

	dotBar := dotStyleOf(p.DotStyle) == DotShapeBar
	dotBarProgress := core.BoolVar(p.Autoplay > 0 && dotBar && strings.TrimSpace(p.DotIcon) == "")
	autoplayDur := ""
	if dotBarProgress != "" {
		autoplayDur = strconv.FormatFloat(p.Autoplay, 'f', -1, 64) + "s"
	}

	vars := map[string]string{
		"gap":         gap,
		"trackHeight": "100%", "slideHeight": "100%",
		"ratio":  presetRatios[p.AspectRatio],
		"radius": p.Radius,

		"pvDesktop": strconv.Itoa(desktop),
		"pvTablet":  strconv.Itoa(tablet),
		"pvMobile":  strconv.Itoa(mobile),
		"hasTablet": core.BoolVar(p.PerView.Tablet > 0),
		"hasMobile": core.BoolVar(p.PerView.Mobile > 0),

		"objectFit":    objectFit,
		"captionAlign": align,
		"overlayColor": overlay,

		"isOverlay": core.BoolVar(captionMode == CaptionOverlay),
		"isBelow":   core.BoolVar(captionMode == CaptionBelow),
		"isCenter":  core.BoolVar(align == "center"),

		// 箭头/圆点样式：与 core.slider 同名同义的变量，零值不产出声明。
		"arrowSize":   pxOrEmpty(p.ArrowSize),
		"arrowRadius": percentOrEmpty(p.ArrowRadius),
		"arrowBg":     p.ArrowBg,
		"arrowColor":  p.ArrowColor,
		// 底色填成透明 = 不要底盘：CSS 据此把边框和阴影一起收掉。
		"arrowBgTransparent": core.BoolVar(core.IsTransparentColor(p.ArrowBg)),

		"arrowSquare":  core.BoolVar(arrowStyleOf(p.ArrowStyle) == ArrowSquare),
		"arrowGhost":   core.BoolVar(arrowStyleOf(p.ArrowStyle) == ArrowGhost),
		"arrowOutline": core.BoolVar(arrowStyleOf(p.ArrowStyle) == ArrowOutline),
		"arrowOutside": core.BoolVar(arrowPositionOf(p.ArrowPosition) == ArrowOutside),

		"dotSize":        pxOrEmpty(p.DotSize),
		"dotGap":         pxOrEmpty(p.DotGap),
		"dotColor":       p.DotColor,
		"dotActiveColor": p.DotActiveColor,
		"dotBar":         core.BoolVar(dotBar),
		"dotWorm":        core.BoolVar(dotStyleOf(p.DotStyle) == DotShapeWorm),
		"dotBarProgress": dotBarProgress,
		"autoplayDur":    autoplayDur,
	}
	if err := core.ApplyComponentCSSTmpl(b, sel, imagecarouselCSS, vars); err != nil {
		core.ReportCSSCompileFailure("imagecarousel", err)
	}
}

type SlideView struct {
	Index int

	// Path 是稳定的数组项路径，含索引；编辑器用它定位条目，不参与业务渲染。
	Path string

	AnchorID string

	URL       string
	MobileURL string

	Width, Height             int
	MobileWidth, MobileHeight int

	Alt string

	Title string

	Subtitle string

	HasCaption bool

	ButtonText string

	HasButton bool

	IsLink bool

	Href string

	Blank bool

	Loading string

	FetchHigh bool
}

type DotItem struct {
	Anchor string

	// Goto 是这一页的起始图序号（页序号 × 步长），脚本点圆点时按它定位。
	Goto int

	// Number 是给模板取词的 1 起序号。
	Number string

	// Icon 是作者换上的圆点图标（原始 svg 串）：空表示沿用 DotStyle 的圆点/短横线。
	Icon string
}

type View struct {
	InstanceID string

	// Effect 是**生效**效果：B 类（3D 单张）遇到多张同屏时已降级为 slide。
	Effect string

	// IsSlide 决定模板结构：slide 走滚动轨道，其余走绝对叠层 + 第一张占位。
	IsSlide bool

	// NeedsSizer 只在叠层模式为真：绝对定位的屏不撑高度，
	// 用第一张图的隐藏副本把视口高度定下来（未设宽高比时也能撑住）。
	NeedsSizer bool

	Step int

	Total int

	HasAutoplay bool

	Autoplay string

	Loop bool

	ShowArrows bool

	ShowDots bool

	Slides []SlideView

	Dots []DotItem

	PrevIcon string
	NextIcon string
}

// 只采用同一条记录中的原图宽高，裁剪后的衍生图比例不能代表原图。
func originalSize(variants []core.AssetVariant) (int, int) {
	for _, item := range variants {
		if item.OriginalWidth > 0 && item.OriginalHeight > 0 {
			return item.OriginalWidth, item.OriginalHeight
		}
	}
	return 0, 0
}

func BuildView(instanceID string, p *Props, ctx *core.RenderContext) View {
	captionMode := p.CaptionMode
	if captionMode == "" {
		captionMode = CaptionOverlay
	}

	_, _, _, maxPerView := resolvePerView(p)
	effect := effectOf(p)
	// B 类效果遇到多张同屏会各自做 3D 位移，视觉上必然错乱：
	// 渲染按 slide 处理，用户选的效果值原样保留（不静默改数据）。
	if effectStackedOnly(effect) && maxPerView > 1 {
		effect = EffectSlide
	}
	step := slidesToScroll(p)

	v := View{
		InstanceID: instanceID,
		Effect:     effect,
		IsSlide:    effect == EffectSlide,
		Step:       step,
		Total:      len(p.Items),
		Loop:       p.Loop,
		ShowArrows: p.ShowArrows,
		ShowDots:   p.ShowDots,
	}
	if p.Autoplay > 0 {
		v.HasAutoplay = true
		v.Autoplay = strconv.FormatFloat(p.Autoplay, 'f', -1, 64)
	}

	v.Slides = make([]SlideView, 0, len(p.Items))
	for i := range p.Items {
		it := p.Items[i]
		sv := SlideView{
			Index: i,
			Path:  "items[" + strconv.Itoa(i) + "]",
			// 圆点是 <a href="#sky-slide-…"> 锚点：脚本没跑起来时也能跳到对应屏。
			AnchorID:   "sky-slide-" + instanceID + "-" + strconv.Itoa(i),
			URL:        it.URL,
			MobileURL:  it.MobileURL,
			Alt:        it.Alt,
			Title:      it.Title,
			Subtitle:   it.Subtitle,
			ButtonText: it.ButtonText,
			HasButton:  it.ButtonText != "",
			IsLink:     it.Link != "",
			Href:       it.Link,
			Blank:      it.LinkTarget == "_blank",
			Loading:    "lazy",
		}
		if i == 0 && strings.TrimSpace(it.URL) != "" && ctx.ClaimHeroImage(p.Advanced.HideOn) {
			sv.Loading = "eager"
			sv.FetchHigh = true
			// 只为页面提名的原比例首图预留空间，隐藏占位复用同一组尺寸。
			if ctx != nil && ctx.HeroImageClaimed != nil && ctx.AssetProbe != nil && presetRatios[p.AspectRatio] == "" {
				sv.Width, sv.Height = originalSize(ctx.AssetProbe(sv.URL))
				if sv.MobileURL == sv.URL {
					sv.MobileWidth, sv.MobileHeight = sv.Width, sv.Height
				} else if sv.MobileURL != "" {
					sv.MobileWidth, sv.MobileHeight = originalSize(ctx.AssetProbe(sv.MobileURL))
				}
			}
		}
		sv.HasCaption = captionMode != CaptionNone && (sv.Title != "" || sv.Subtitle != "" || sv.HasButton)
		v.Slides = append(v.Slides, sv)
	}

	// 叠层模式下屏是绝对定位的，视口高度靠第一张图的隐藏副本撑住；
	// slide 模式轨道参与普通流，不需要占位。
	v.NeedsSizer = !v.IsSlide && len(v.Slides) > 0

	if p.ShowDots && len(v.Slides) > 0 {
		// 圆点按桌面档（三端断点的解析上限）预生成：构建期不知道浏览器的当前断点，
		// 更窄的断点页数更多时由脚本克隆补齐，更少时由脚本隐藏多余的。
		// 圆点图标逐颗内联同一份 svg：脚本克隆补页时随 outerHTML 一起带过去。
		dotIcon, _ := core.IconSVGClass(p.DotIcon, "")
		desktop, _, _, _ := resolvePerView(p)
		pages := core.CarouselPageCount(len(v.Slides), desktop, v.Step)
		v.Dots = make([]DotItem, 0, pages)
		for i := 0; i < pages; i++ {
			start := i * v.Step
			if start > len(v.Slides)-1 {
				start = len(v.Slides) - 1
			}
			v.Dots = append(v.Dots, DotItem{Anchor: v.Slides[start].AnchorID, Goto: i, Number: strconv.Itoa(i + 1), Icon: dotIcon})
		}
	}
	if p.ShowArrows {
		if svg, ok := core.IconSVGClass(arrowIconName(p.ArrowPrevIcon, "chevron-left"), "sky-imgcarousel-arrow-icon"); ok {
			v.PrevIcon = svg
		}
		if svg, ok := core.IconSVGClass(arrowIconName(p.ArrowNextIcon, "chevron-right"), "sky-imgcarousel-arrow-icon"); ok {
			v.NextIcon = svg
		}
	}
	return v
}

// DeclareFeatures 声明的属性决定构建期注入哪些增强脚本：
// data-imgcarousel 命中本包登记的 block（与 core.slider 的 data-slider 互不命中，
// 页面上不会同时跑两套轮播实现），其余属性供选择器与脚本本身使用。
// arrowIconName 返回作者选的箭头图标；空值回落到基座 chevron。
// 合法性在 ValidateSelf 判，渲染端只认 IconSVGClass 的 ok，不输出坏 svg。
func arrowIconName(custom, fallback string) string {
	if strings.TrimSpace(custom) == "" {
		return fallback
	}
	return custom
}

func (v View) DeclareFeatures() (attrs, classes []string) {
	if v.InstanceID != "" {
		attrs = append(attrs, "data-imgcarousel")
	}
	if v.HasAutoplay {
		attrs = append(attrs, "data-autoplay")
	}
	if v.Loop {
		attrs = append(attrs, "data-loop")
	}

	attrs = append(attrs, "data-imgcarousel-track", "data-effect", "data-step", "data-total")
	if v.ShowArrows {
		attrs = append(attrs, "data-prev", "data-next")
	}
	return attrs, nil
}

func nodeViewOf(node *core.Node, topLevel bool, ctx *core.RenderContext) (*core.NodeView, error) {
	// 图集字段优先：填了 itemsField 就按当前实体的图集渲染，手填 items 只作编辑器占位。
	patched, err := withItemsField(node, ctx)
	if err != nil {
		return nil, err
	}
	nv, err := core.AtomViewOf(patched, topLevel, ctx, Type, "imagecarousel", CompileCSS,
		func(p *Props) View { return BuildView(ctx.DOMID(node.ID), p, ctx) })
	if err != nil {
		return nil, err
	}
	// 顶层节段与 core.slider 保持一致的外边距语义（sky-section）。
	if topLevel {
		nv.Classes = strings.TrimSpace(nv.Classes + " " + core.SectionClass)
	}
	return nv, nil
}

// withItemsField 在渲染前把「当前实体数组字段」解析成轮播项。
//
// 只在构建期改克隆节点：原文档保持作者手填的 items，
// 编辑器画布与发布产物因此共用同一份 Props 结构。
func withItemsField(node *core.Node, ctx *core.RenderContext) (*core.Node, error) {
	if node == nil || ctx == nil || ctx.Content == nil || len(node.Props) == 0 {
		return node, nil
	}
	p, err := core.DecodeProps[Props](node.Props)
	if err != nil {
		return nil, err
	}
	field := strings.TrimSpace(p.ItemsField)
	if field == "" {
		return node, nil
	}
	raw, err := ctx.Content.ResolveString(field)
	if err != nil {
		return nil, err
	}
	media := core.ParseMediaURLs(raw)
	if len(media) == 0 {
		return node, nil
	}
	items := make([]Item, 0, len(media))
	for _, m := range media {
		items = append(items, Item{URL: m.URL, Alt: m.Alt, Title: m.Caption})
	}
	return core.WithMediaItems(node, items)
}
