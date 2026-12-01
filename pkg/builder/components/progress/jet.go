package progress

import (
	"strconv"

	"go_wp/pkg/builder/core"
)

func CompileCSS(id string, p *Props, b *core.CSSBuckets) {
	compileCSS(id, p, b)
}

type View struct {
	ValueNow string

	ValueMax string

	Label string

	HasLabel bool

	ShowPercent bool
	PercentText string
}

func BuildView(p *Props) View {
	return View{
		ValueNow:    strconv.Itoa(p.Value),
		ValueMax:    strconv.Itoa(effectiveMax(p)),
		Label:       p.Label,
		HasLabel:    p.Label != "",
		ShowPercent: p.ShowPercent,
		PercentText: strconv.Itoa(percent(p)) + "%",
	}
}

func nodeViewOf(node *core.Node, topLevel bool, ctx *core.RenderContext) (*core.NodeView, error) {
	return core.AtomViewOf(node, topLevel, ctx, Type, "progress", CompileCSS, BuildView)
}
