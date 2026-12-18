package counter

import (
	"strconv"

	"go_wp/pkg/builder/core"
)

func CompileCSS(id string, p *Props, b *core.CSSBuckets) {
	compileCSS(id, p, b)
}

type View struct {
	StartData    string
	EndData      string
	DecimalsData string
	DurationData string

	CSSMode      bool
	ThousandsSep bool
	Odometer     bool

	Value string

	Prefix   string
	Suffix   string
	Label    string
	Sublabel string
}

func BuildView(p *Props) View {
	duration := p.Duration
	if duration <= 0 {
		duration = 2
	}
	cssMode := !p.Odometer && p.Decimals == 0 && !p.ThousandsSep
	value := formatNumSep(p.End, p.Decimals, p.ThousandsSep)
	if cssMode {
		value = ""
	}
	return View{
		CSSMode:      cssMode,
		ThousandsSep: p.ThousandsSep,
		Odometer:     p.Odometer,
		StartData:    strconv.FormatFloat(p.Start, 'f', -1, 64),
		EndData:      strconv.FormatFloat(p.End, 'f', -1, 64),
		DecimalsData: strconv.Itoa(p.Decimals),
		DurationData: strconv.FormatFloat(duration, 'f', -1, 64),
		Value:        value,
		Prefix:       p.Prefix,
		Suffix:       p.Suffix,
		Label:        p.Label,
		Sublabel:     p.Sublabel,
	}
}

func (v View) DeclareFeatures() (attrs, classes []string) {
	if v.CSSMode {
		return nil, nil
	}
	attrs = []string{"data-counter", "data-start", "data-end", "data-decimals", "data-duration"}
	if v.ThousandsSep {
		attrs = append(attrs, "data-thousands")
	}
	if v.Odometer {
		attrs = append(attrs, "data-odometer")
	}
	return attrs, nil
}

func nodeViewOf(node *core.Node, topLevel bool, ctx *core.RenderContext) (*core.NodeView, error) {
	return core.AtomViewOf(node, topLevel, ctx, Type, "counter", CompileCSS, BuildView)
}
