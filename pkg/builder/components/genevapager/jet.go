package genevapager

import (
	"fmt"
	"strings"

	"go_wp/pkg/builder/core"
)

type ViewItem struct {
	Index    int
	Title    string
	Subtitle string
	Metric   string
	Desc     string
}

type View struct {
	Items      []ViewItem
	TotalText  string
	AutoplayMs int
}

func BuildView(p *Props) View {
	items := make([]ViewItem, 0, len(p.Items))
	for i, it := range p.Items {
		items = append(items, ViewItem{
			Index:    i,
			Title:    strings.TrimSpace(it.Title),
			Subtitle: strings.TrimSpace(it.Subtitle),
			Metric:   strings.TrimSpace(it.Metric),
			Desc:     strings.TrimSpace(it.Desc),
		})
	}
	return View{
		Items:      items,
		TotalText:  fmt.Sprintf("%02d", len(items)),
		AutoplayMs: max(0, p.AutoplayMs),
	}
}

func (v View) DeclareFeatures() (attrs, classes []string) {
	return []string{"data-genevapager"}, nil
}

func nodeViewOf(node *core.Node, topLevel bool, ctx *core.RenderContext) (*core.NodeView, error) {
	return core.AtomViewOf(node, topLevel, ctx, Type, "genevapager", CompileCSS, BuildView)
}
