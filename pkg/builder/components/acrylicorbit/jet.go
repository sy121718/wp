package acrylicorbit

import (
	"fmt"
	"strings"

	"go_wp/pkg/builder/core"
)

type ViewItem struct {
	Index  int
	Slot   int
	Title  string
	Tag    string
	Metric string
	Desc   string
}

type View struct {
	Items     []ViewItem
	TotalText string
}

func slotOf(idx, active, total int) int {
	if total <= 0 {
		return 0
	}
	diff := ((idx - active) % total + total) % total
	if diff > total/2 {
		diff -= total
	}
	return diff
}

func BuildView(p *Props) View {
	total := len(p.Items)
	items := make([]ViewItem, 0, total)
	for i, it := range p.Items {
		items = append(items, ViewItem{
			Index:  i,
			Slot:   slotOf(i, 0, total),
			Title:  strings.TrimSpace(it.Title),
			Tag:    strings.TrimSpace(it.Tag),
			Metric: strings.TrimSpace(it.Metric),
			Desc:   strings.TrimSpace(it.Desc),
		})
	}
	return View{
		Items:     items,
		TotalText: fmt.Sprintf("%02d", total),
	}
}

func (v View) DeclareFeatures() (attrs, classes []string) {
	return []string{"data-acrylicorbit"}, nil
}

func nodeViewOf(node *core.Node, topLevel bool, ctx *core.RenderContext) (*core.NodeView, error) {
	return core.AtomViewOf(node, topLevel, ctx, Type, "acrylicorbit", CompileCSS, BuildView)
}
