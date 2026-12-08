package datalist

import (
	"strings"

	"go_wp/pkg/builder/core"
)

func CompileCSS(id string, p *Props, b *core.CSSBuckets) {
	compileCSS(id, p, b)
}

type ItemView struct {
	Label     string
	Text      string
	Note      string
	HasNote   bool
	Highlight bool
}

type View struct {
	Title    string
	HasTitle bool
	Layout   string
	Items    []ItemView
}

func BuildView(p *Props) View {
	items := make([]ItemView, 0, len(p.Items))
	for _, it := range p.Items {
		note := strings.TrimSpace(it.Note)
		items = append(items, ItemView{
			Label:     it.Label,
			Text:      it.Text,
			Note:      note,
			HasNote:   note != "",
			Highlight: it.Highlight,
		})
	}
	title := strings.TrimSpace(p.Title)
	return View{
		Title:    title,
		HasTitle: title != "",
		Layout:   effectiveLayout(p.Layout),
		Items:    items,
	}
}

func nodeViewOf(node *core.Node, topLevel bool, ctx *core.RenderContext) (*core.NodeView, error) {
	return core.AtomViewOf(node, topLevel, ctx, Type, "datalist", CompileCSS, BuildView)
}
