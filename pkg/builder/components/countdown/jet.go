package countdown

import (
	"strings"
	"time"

	"go_wp/pkg/builder/core"
)

func CompileCSS(id string, p *Props, b *core.CSSBuckets) {
	compileCSS(id, p, b)
}

type UnitView struct {
	Unit string

	Label string

	Custom bool

	Sep bool
}

type View struct {
	TargetData string

	ShowDaysData string

	FlipCard bool

	ExpiredText string
	HasExpired  bool
	CustomUnits bool

	Units []UnitView
}

var customUnitLabels = map[string][4]string{
	"short-en": {"D", "H", "M", "S"},
	"en":       {"Days", "Hrs", "Min", "Sec"},
	"zh":       {"天", "时", "分", "秒"},
}

func BuildView(p *Props) View {
	expired := strings.TrimSpace(p.ExpiredText)
	v := View{ShowDaysData: "0", FlipCard: p.FlipCard, ExpiredText: expired, HasExpired: expired != ""}
	if p.ShowDays {
		v.ShowDaysData = "1"
	}
	if t, ok := parseTargetDate(p.TargetDate); ok {
		v.TargetData = t.UTC().Format(time.RFC3339Nano)
	}

	var labels [4]string
	if custom, ok := customUnitLabels[p.UnitStyle]; ok {
		labels = custom
		v.CustomUnits = true
	}

	units := []UnitView{
		{Unit: "hours", Label: labels[1], Custom: v.CustomUnits},
		{Unit: "minutes", Label: labels[2], Custom: v.CustomUnits},
		{Unit: "seconds", Label: labels[3], Custom: v.CustomUnits},
	}
	if p.ShowDays {
		units = append([]UnitView{{Unit: "days", Label: labels[0], Custom: v.CustomUnits}}, units...)
	}
	for i := range units {
		units[i].Sep = i < len(units)-1
	}
	v.Units = units
	return v
}

const (
	TextKeyDays = "countDays"

	TextKeyHours = "countHours"

	TextKeyMinutes = "countMinutes"

	TextKeySeconds = "countSeconds"
)

func (v View) DeclareFeatures() (attrs, classes []string) {
	attrs = append(attrs, "data-countdown", "data-target", "data-show-days")
	if v.FlipCard {
		attrs = append(attrs, "data-flip")
	}
	if len(v.Units) > 0 {
		attrs = append(attrs, "data-unit")
	}
	return attrs, nil
}

func nodeViewOf(node *core.Node, topLevel bool, ctx *core.RenderContext) (*core.NodeView, error) {
	return core.AtomViewOf(node, topLevel, ctx, Type, "countdown", CompileCSS, BuildView)
}
