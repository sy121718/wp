package reaction

import (
	"strings"

	"go_wp/pkg/builder/core"
)

type ViewItem struct {
	Emoji string
	Label string
	Count int
}

type View struct {
	Items      []ViewItem
	MaxCombo   int
	ShowLabel  bool
	ShowTotal  bool
	TotalCount int
}

func BuildView(p *Props) View {
	items := make([]ViewItem, 0, len(p.Items))
	total := 0
	for _, it := range p.Items {
		c := max(0, it.Count)
		emoji := strings.TrimSpace(it.Emoji)
		if emoji == "" {
			emoji = "👍"
		}
		items = append(items, ViewItem{
			Emoji: emoji,
			Label: strings.TrimSpace(it.Label),
			Count: c,
		})
		total += c
	}
	maxCombo := p.MaxCombo
	if maxCombo <= 0 {
		maxCombo = 20
	}
	return View{
		Items:      items,
		MaxCombo:   maxCombo,
		ShowLabel:  p.ShowLabel,
		ShowTotal:  p.ShowTotal,
		TotalCount: total,
	}
}

func (v View) DeclareFeatures() (attrs, classes []string) {
	return []string{"data-reaction"}, nil
}

func nodeViewOf(node *core.Node, topLevel bool, ctx *core.RenderContext) (*core.NodeView, error) {
	return core.AtomViewOf(node, topLevel, ctx, Type, "reaction", CompileCSS, BuildView)
}
