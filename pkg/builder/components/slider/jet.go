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
		DataSlider: instanceID,
		Loop:       p.Loop,
		ShowArrows: p.ShowArrows,
		ShowDots:   p.ShowDots,
	}
	if p.Autoplay > 0 {
		v.HasAutoplay = true
		v.Autoplay = strconv.FormatFloat(p.Autoplay, 'f', -1, 64)
	}

	if p.ShowDots {
		v.Dots = make([]DotItem, 0, slides)
		for i := range slides {
			v.Dots = append(v.Dots, DotItem{
				Anchor: "sky-slide-" + instanceID + "-" + strconv.Itoa(i),
			})
		}
	}
	if p.ShowArrows {
		if svg, ok := core.IconSVGClass("chevron-left", "sky-slider-arrow-icon"); ok {
			v.PrevIcon = svg
		}
		if svg, ok := core.IconSVGClass("chevron-right", "sky-slider-arrow-icon"); ok {
			v.NextIcon = svg
		}
	}
	return v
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

	classes, customID := core.AdvancedClasses(node, &p, ctx)
	cls := strings.Join(classes, " ")
	if topLevel {
		cls += " " + core.SectionClass
	}

	children, err := ctx.BuildChildren(node.Children)
	if err != nil {
		return nil, err
	}

	CompileCSS(node.ID, &p, ctx.CSS)
	view := BuildView(ctx.DOMID(node.ID), len(node.Children), &p)
	core.ApplyI18n(&view, ctx)
	core.DeclareViewFeatures(&view, ctx)

	return &core.NodeView{
		Type:     Type,
		Template: "slider",
		NodeID:   node.ID,
		Classes:  cls,
		CustomID: customID,
		TopLevel: topLevel,
		Props:    p,
		Children: children,
		V:        view,
	}, nil
}
