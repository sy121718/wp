package faq

import (
	"go_wp/pkg/builder/core"
	"go_wp/pkg/richtext"
)

func CompileCSS(id string, p *Props, b *core.CSSBuckets) {
	compileCSS(id, p, b)
}

type FaqItemView struct {
	Question string

	Answer string

	Open bool
}

type View struct {
	Items []FaqItemView

	ChevronIcon string

	FAQJSONLD string
}

func BuildView(p *Props) View {
	items := make([]FaqItemView, 0, len(p.Items))
	for _, it := range p.Items {
		items = append(items, FaqItemView{Question: it.Question, Answer: richtext.RichTextHTML(it.Answer), Open: it.Open})
	}
	view := View{Items: items, FAQJSONLD: FAQPageJSONLD(p)}
	if svg, ok := core.IconSVGClass("chevron-down", "sky-faq-chevron"); ok {
		view.ChevronIcon = svg
	}
	return view
}

func nodeViewOf(node *core.Node, topLevel bool, ctx *core.RenderContext) (*core.NodeView, error) {
	return core.AtomViewOf(node, topLevel, ctx, Type, "faq", CompileCSS, BuildView)
}
