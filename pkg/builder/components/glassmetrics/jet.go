package glassmetrics

import (
	"strings"

	"go_wp/pkg/builder/core"
)

type ViewItem struct {
	Title     string
	Value     string
	Delta     string
	ToneClass string
	Caption   string
}

type View struct {
	Items []ViewItem
}

func BuildView(p *Props) View {
	items := make([]ViewItem, 0, len(p.Items))
	for _, it := range p.Items {
		tone := strings.TrimSpace(it.Tone)
		toneClass := "is-neutral"
		switch tone {
		case "up":
			toneClass = "is-up"
		case "down":
			toneClass = "is-down"
		}
		items = append(items, ViewItem{
			Title:     strings.TrimSpace(it.Title),
			Value:     strings.TrimSpace(it.Value),
			Delta:     strings.TrimSpace(it.Delta),
			ToneClass: toneClass,
			Caption:   strings.TrimSpace(it.Caption),
		})
	}
	return View{Items: items}
}

func (v View) DeclareFeatures() (attrs, classes []string) {
	return []string{"data-glassmetrics"}, nil
}

func nodeViewOf(node *core.Node, topLevel bool, ctx *core.RenderContext) (*core.NodeView, error) {
	return core.AtomViewOf(node, topLevel, ctx, Type, "glassmetrics", CompileCSS, BuildView)
}
