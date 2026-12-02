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

	Sep bool
}

type View struct {
	TargetData string

	ShowDaysData string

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
	v := View{ShowDaysData: "0", ExpiredText: expired, HasExpired: expired != ""}
	if p.ShowDays {
		v.ShowDaysData = "1"
	}
	if t, ok := parseTargetDate(p.TargetDate); ok {
		v.TargetData = t.UTC().Format(time.RFC3339Nano)
	}

	labels := [4]string{"天", "时", "分", "秒"}
	if custom, ok := customUnitLabels[p.UnitStyle]; ok {
		labels = custom
		v.CustomUnits = true
	}

	units := []UnitView{
		{Unit: "hours", Label: labels[1]},
		{Unit: "minutes", Label: labels[2]},
		{Unit: "seconds", Label: labels[3]},
	}
	if p.ShowDays {
		units = append([]UnitView{{Unit: "days", Label: labels[0]}}, units...)
	}
	for i := range units {
		units[i].Sep = i < len(units)-1
	}
	v.Units = units
	return v
}

const (
	TextKeyDays = "site.component.countdown.days"

	TextKeyHours = "site.component.countdown.hours"

	TextKeyMinutes = "site.component.countdown.minutes"

	TextKeySeconds = "site.component.countdown.seconds"
)

var unitText = map[string]struct{ Key, Fallback string }{
	"days":    {Key: TextKeyDays, Fallback: "天"},
	"hours":   {Key: TextKeyHours, Fallback: "时"},
	"minutes": {Key: TextKeyMinutes, Fallback: "分"},
	"seconds": {Key: TextKeySeconds, Fallback: "秒"},
}

func (v *View) ApplyI18n(text func(key, fallback string) string) {
	if v == nil || v.CustomUnits {
		return
	}
	for i := range v.Units {
		u := &v.Units[i]
		meta, ok := unitText[u.Unit]
		if !ok {
			continue
		}
		if text == nil {
			u.Label = meta.Fallback
			continue
		}
		u.Label = text(meta.Key, meta.Fallback)
	}
}

func (v View) DeclareFeatures() (attrs, classes []string) {
	attrs = append(attrs, "data-countdown", "data-target", "data-show-days")
	if len(v.Units) > 0 {
		attrs = append(attrs, "data-unit")
	}
	return attrs, nil
}

func nodeViewOf(node *core.Node, topLevel bool, ctx *core.RenderContext) (*core.NodeView, error) {
	return core.AtomViewOf(node, topLevel, ctx, Type, "countdown", CompileCSS, BuildView)
}
