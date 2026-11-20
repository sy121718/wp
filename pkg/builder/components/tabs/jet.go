package tabs

import (
	"strconv"

	"go_wp/pkg/builder/core"
)

func CompileCSS(id string, p *Props, b *core.CSSBuckets) {
	compileCSS(id, p, b)
}

type TabView struct {
	ID string

	Name string

	Checked bool

	Label string
}

type View struct {
	Tabs []TabView

	Vertical bool
}

// BuildView 将单次渲染的 DOM 身份用于原生标签关联与单选分组。
func BuildView(instanceID string, p *Props) View {
	tabs := make([]TabView, 0, len(p.Tabs))
	for i, t := range p.Tabs {
		tabs = append(tabs, TabView{
			ID:      "sky-tabs-" + instanceID + "-" + strconv.Itoa(i),
			Name:    "sky-tabs-" + instanceID,
			Checked: i == 0,
			Label:   t.Label,
		})
	}
	return View{Tabs: tabs, Vertical: p.Vertical}
}
