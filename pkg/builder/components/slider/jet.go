package slider

import (
	"strconv"
	"strings"

	"go_wp/pkg/builder/core"
)

func CompileCSS(id string, p *Props, b *core.CSSBuckets) {
	compileCSS(id, p, b)
}

type View struct {
	DataSlider string

	HasAutoplay bool

	Autoplay string

	Loop bool

	ShowArrows bool

	ShowDots bool

	ArrowBottom bool

	IsProgress bool

	PrevLabel string
	NextLabel string

	PrevIcon string
	NextIcon string

	SlideLabel string

	Dots []DotItem
}

type DotItem struct {
	Anchor string

	Label string

	// Icon 是作者换上的圆点图标（原始 svg 串）：空表示沿用 DotStyle 的圆点/短横线。
	Icon string
}

const (
	TextKeyPrev = "site.component.slider.prev"

	TextKeyNext = "site.component.slider.next"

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

// BuildView 使用当前轮播实例的 ID 关联圆点与幻灯片。
func BuildView(instanceID string, slides int, p *Props) View {
	v := View{
		DataSlider:  instanceID,
		Loop:        p.Loop,
		ShowArrows:  p.ShowArrows,
		ShowDots:    p.ShowDots,
		ArrowBottom: arrowPositionOf(p.ArrowPosition) == ArrowBottom,
		IsProgress:  dotStyleOf(p.DotStyle) == DotShapeProgress,
	}
	if p.Autoplay > 0 {
		v.HasAutoplay = true
		v.Autoplay = strconv.FormatFloat(p.Autoplay, 'f', -1, 64)
	}

	if p.ShowDots {
		// 圆点图标与箭头同一条规则：认不出的名字不渲染 svg（校验阶段已拦），
		// 免得作者拿到一颗空白圆点却不知道为什么。
		dotIcon, _ := core.IconSVGClass(p.DotIcon, "")
		v.Dots = make([]DotItem, 0, slides)
		for i := range slides {
			v.Dots = append(v.Dots, DotItem{
				Anchor: "sky-slide-" + instanceID + "-" + strconv.Itoa(i),
				Icon:   dotIcon,
			})
		}
	}
	if p.ShowArrows {
		if svg, ok := core.IconSVGClass(arrowIconName(p.ArrowPrevIcon, "chevron-left"), "sky-slider-arrow-icon"); ok {
			v.PrevIcon = svg
		}
		if svg, ok := core.IconSVGClass(arrowIconName(p.ArrowNextIcon, "chevron-right"), "sky-slider-arrow-icon"); ok {
			v.NextIcon = svg
		}
	}
	return v
}

// arrowIconName 返回作者选的箭头图标；空值回落到基座 chevron。
// 只做名字回落，不在这里判合法性 —— 校验在 ValidateSelf，渲染端只认 IconSVGClass 的 ok。
func arrowIconName(custom, fallback string) string {
	if strings.TrimSpace(custom) == "" {
		return fallback
	}
	return custom
}

func (v View) DeclareFeatures() (attrs, classes []string) {
	if v.DataSlider != "" {
		attrs = append(attrs, "data-slider")
	}
	if v.HasAutoplay {
		attrs = append(attrs, "data-autoplay")
	}
	if v.Loop {
		attrs = append(attrs, "data-loop")
	}

	// data-viewport 标在滚动容器上（enhance.js 按它取滚动目标），data-track 仍在轨道上。
	attrs = append(attrs, "data-viewport", "data-track")
	if v.ShowArrows {
		attrs = append(attrs, "data-prev", "data-next")
	}
	if v.ShowDots && v.IsProgress {
		attrs = append(attrs, "data-progress", "data-progress-fill")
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
		cls += " " + core.SectionClass
	}

	children, err := ctx.BuildChildren(node.Children)
	if err != nil {
		return nil, err
	}

	view := BuildView(ctx.DOMID(node.ID), len(node.Children), &p)
	core.ApplyI18n(&view, ctx)
	core.DeclareViewFeatures(&view, ctx)

	return &core.NodeView{
		Type:     Type,
		Template: "slider",
		NodeID:   node.ID,
		Classes:  cls,
		TopLevel: topLevel,
		Props:    p,
		Children: children,
		V:        view,
	}, nil
}
