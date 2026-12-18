package progress

import (
	"math"
	"strconv"
	"strings"

	"go_wp/pkg/builder/core"
)

func CompileCSS(id string, p *Props, b *core.CSSBuckets) {
	compileCSS(id, p, b)
}

type SegmentView struct {
	Deg int
	Lit bool
}

type View struct {
	Variant string

	ValueNow string

	ValueMax string

	Label string

	HasLabel bool

	ShowPercent bool
	PercentText string

	Segments []SegmentView
}

func BuildView(p *Props) View {
	variant := strings.TrimSpace(p.Variant)
	if variant == "" {
		variant = "bar"
	}
	pct := percent(p)
	litCount := int(math.Round(float64(pct) * 12.0 / 100.0))
	segs := make([]SegmentView, 12)
	for i := range 12 {
		segs[i] = SegmentView{
			Deg: i * 30,
			Lit: i < litCount,
		}
	}
	return View{
		Variant:     variant,
		ValueNow:    strconv.Itoa(p.Value),
		ValueMax:    strconv.Itoa(effectiveMax(p)),
		Label:       p.Label,
		HasLabel:    p.Label != "",
		ShowPercent: p.ShowPercent,
		PercentText: strconv.Itoa(pct) + "%",
		Segments:    segs,
	}
}

func nodeViewOf(node *core.Node, topLevel bool, ctx *core.RenderContext) (*core.NodeView, error) {
	return core.AtomViewOf(node, topLevel, ctx, Type, "progress", CompileCSS, BuildView)
}
