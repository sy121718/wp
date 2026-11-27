package infoboxcarousel

import (
	"strconv"
	"strings"

	"go_wp/pkg/builder/core"
)

func CompileCSS(id string, p *Props, b *core.CSSBuckets) {
	compileCSS(id, p, b)
}

// CardView 是一屏的展示事实。所有「有没有」都在 Go 侧算完，模板只做 if 输出，
// 空值不产出（仓库铁律）：空标题不出标签、空按钮不出按钮、空链接不包 a。
type CardView struct {
	AnchorID string

	// 图标区四档的解释结果。HasVisual 决定图标区容器要不要产出；
	// 三个 Is* 至多命中一个。
	HasVisual    bool
	IsIcon       bool
	IsNumber     bool
	IsBackground bool

	Image    string
	ImageAlt string
	IconText string

	// OverlayAlpha 是遮罩的 alpha 值（0.35），只在背景图模式使用。
	OverlayAlpha string

	Title    string
	Subtitle string
	Content  string

	ButtonText string

	// CardIsLink：没有按钮文字时整张卡片是链接；ButtonIsLink：按钮自身承接链接。
	// 两者互斥 —— 整卡是 <a> 时按钮只能渲染成 <span>，否则会嵌套 a（浏览器会拆 DOM）。
	CardIsLink   bool
	ButtonIsLink bool
	Href         string
	Blank        bool

	Loading   string
	FetchHigh bool
}

type DotItem struct {
	Anchor string

	Label string

	// Icon 是作者换上的圆点图标（原始 svg 串）：空表示沿用 DotStyle 的圆点/短横线。
	Icon string
}

type View struct {
	InstanceID string

	HasAutoplay bool

	Autoplay string

	Loop bool

	ShowArrows bool

	ShowDots bool

	Cards []CardView
	Dots  []DotItem

	PrevLabel string
	NextLabel string

	PrevIcon string
	NextIcon string

	SlideLabel string
}

// 复用 core.slider 已登记的词条：同一个语义（上一张 / 下一张 / 第 N 张），
// 不新造 key —— 重复声明只会多出一份待翻译文案。
const (
	TextKeyPrev       = "site.component.slider.prev"
	TextKeyNext       = "site.component.slider.next"
	TextKeySlideLabel = "site.component.slider.slide_label"
)

const (
	textFallbackPrev       = "上一张"
	textFallbackNext       = "下一张"
	textFallbackSlideLabel = "第 %s 张"
)

func (v *View) ApplyI18n(text func(key, fallback string) string) {
	if v == nil {
		return
	}
	if text == nil {
		v.PrevLabel, v.NextLabel = textFallbackPrev, textFallbackNext
		v.SlideLabel = textFallbackSlideLabel
		v.fillDotLabels()
		return
	}
	v.PrevLabel = text(TextKeyPrev, textFallbackPrev)
	v.NextLabel = text(TextKeyNext, textFallbackNext)
	v.SlideLabel = text(TextKeySlideLabel, textFallbackSlideLabel)
	v.fillDotLabels()
}

func (v *View) fillDotLabels() {
	for i := range v.Dots {
		v.Dots[i].Label = strings.Replace(v.SlideLabel, "%s", strconv.Itoa(i+1), 1)
	}
}

// BuildView 把 props 归一成展示事实。siteLink 用于站内链接的语言前缀，
// 与 core.infobox 同一口径（外链原样保留）。
func BuildView(instanceID string, p *Props, siteLink func(string) string) View {
	v := View{
		InstanceID: instanceID,
		Loop:       p.Loop,
		ShowArrows: p.ShowArrows,
		ShowDots:   p.ShowDots,
	}
	if p.Autoplay {
		v.HasAutoplay = true
		v.Autoplay = strconv.Itoa(autoplaySeconds)
	}

	v.Cards = make([]CardView, 0, len(p.Items))
	for i := range p.Items {
		it := &p.Items[i]
		c := CardView{
			// 与 core.slider 同一套 id：圆点是 <a href="#sky-slide-…"> 锚点，
			// 零 JS 也能跳到对应屏。
			AnchorID:   "sky-slide-" + instanceID + "-" + strconv.Itoa(i),
			Image:      it.Image,
			ImageAlt:   it.Title,
			IconText:   it.IconText,
			Title:      it.Title,
			Subtitle:   it.Subtitle,
			Content:    it.Content,
			ButtonText: it.ButtonText,
		}

		visual := it.VisualType
		if visual == "" {
			visual = VisualNumber
		}
		hasImage := strings.TrimSpace(it.Image) != ""
		switch visual {
		case VisualIcon:
			// image 为空按 none 处理：不产出空 img。
			if hasImage {
				c.IsIcon = true
				c.HasVisual = true
			}
		case VisualBackground:
			// image 为空按 none 处理：不产出空 background-image。
			if hasImage {
				c.IsBackground = true
				c.HasVisual = true
				c.OverlayAlpha = overlayAlpha(it.Overlay)
			}
		case VisualNumber:
			if strings.TrimSpace(it.IconText) != "" {
				c.IsNumber = true
				c.HasVisual = true
			}
		}

		if link := strings.TrimSpace(it.Link); link != "" {
			c.Href = core.SiteLinkOrSame(siteLink, link)
			c.Blank = it.LinkTarget == "_blank"
			if strings.TrimSpace(it.ButtonText) != "" {
				c.ButtonIsLink = true
			} else {
				c.CardIsLink = true
			}
		}

		// 第一张卡是首屏唯一可见的图，也是 LCP 候选：其余惰性加载。
		c.Loading = "lazy"
		if i == 0 {
			c.Loading = "eager"
			c.FetchHigh = true
		}

		v.Cards = append(v.Cards, c)
	}

	if p.ShowDots {
		dotIcon, _ := core.IconSVGClass(p.DotIcon, "")
		v.Dots = make([]DotItem, 0, len(v.Cards))
		for i := range v.Cards {
			v.Dots = append(v.Dots, DotItem{
				Anchor: "sky-slide-" + instanceID + "-" + strconv.Itoa(i),
				Icon:   dotIcon,
			})
		}
	}
	if p.ShowArrows {
		if svg, ok := core.IconSVGClass(arrowIconName(p.ArrowPrevIcon, "chevron-left"), "sky-ifc-arrow-icon"); ok {
			v.PrevIcon = svg
		}
		if svg, ok := core.IconSVGClass(arrowIconName(p.ArrowNextIcon, "chevron-right"), "sky-ifc-arrow-icon"); ok {
			v.NextIcon = svg
		}
	}
	return v
}

// overlayAlpha 把 0~100 的百分比换成遮罩 alpha。0 按默认 35 处理：
// 背景图模式下完全没有遮罩时白字大概率读不出来，而 0 同时也是「字段未设置」
// 的零值，二者无法区分；需要无遮罩的卡片把图标区改成「无」即可。
func overlayAlpha(n int) string {
	if n <= 0 {
		n = defaultOverlay
	}
	if n > 100 {
		n = 100
	}
	return strconv.FormatFloat(float64(n)/100, 'f', 2, 64)
}

// DeclareFeatures 声明的属性决定构建期注入哪些增强脚本：
// data-slider 命中 slider 包登记的 block，其余属性供选择器与脚本本身使用。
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
		attrs = append(attrs, "data-slider")
	}
	if v.HasAutoplay {
		attrs = append(attrs, "data-autoplay")
	}
	if v.Loop {
		attrs = append(attrs, "data-loop")
	}

	attrs = append(attrs, "data-track")
	if v.ShowArrows {
		attrs = append(attrs, "data-prev", "data-next")
	}
	return attrs, nil
}

func nodeViewOf(node *core.Node, topLevel bool, ctx *core.RenderContext) (*core.NodeView, error) {
	p, err := core.DecodeNodeProps[Props](node)
	if err != nil {
		return nil, err
	}

	classes := core.AdvancedClasses(node, &p, ctx, CompileCSS)
	cls := strings.Join(classes, " ")
	if topLevel {
		// 顶层节段与 core.slider 保持一致的外边距语义（sky-section）。
		cls = strings.TrimSpace(cls + " " + core.SectionClass)
	}

	view := BuildView(ctx.DOMID(node.ID), &p, ctx.ResolveSiteLink)
	core.ApplyI18n(&view, ctx)
	core.DeclareViewFeatures(&view, ctx)

	return &core.NodeView{
		Type:     Type,
		Template: "infoboxcarousel",
		NodeID:   node.ID,
		Classes:  cls,
		TopLevel: topLevel,
		Props:    p,
		V:        view,
	}, nil
}
