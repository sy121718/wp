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

	GroupName string

	ChevronIcon string

	FAQJSONLD string
}

func BuildView(p *Props) View {
	return buildViewWithID(p, "")
}

func buildViewWithID(p *Props, domID string) View {
	items := make([]FaqItemView, 0, len(p.Items))
	alreadyOpen := false
	for _, it := range p.Items {
		open := it.Open
		if p.OneOpen && open {
			if alreadyOpen {
				open = false
			}
			alreadyOpen = true
		}
		items = append(items, FaqItemView{Question: it.Question, Answer: richtext.RichTextHTML(it.Answer), Open: open})
	}
	groupName := ""
	if p.OneOpen && domID != "" {
		groupName = "sky-faq-" + domID
	}
	view := View{Items: items, GroupName: groupName, FAQJSONLD: FAQPageJSONLD(p)}
	if svg, ok := core.IconSVGClass("chevron-down", "sky-faq-chevron"); ok {
		view.ChevronIcon = svg
	}
	return view
}

func nodeViewOf(node *core.Node, topLevel bool, ctx *core.RenderContext) (*core.NodeView, error) {
	return core.AtomViewOf(node, topLevel, ctx, Type, "faq", CompileCSS, func(p *Props) View {
		domID := node.ID
		if ctx != nil {
			domID = ctx.DOMID(node.ID)
		}
		return buildViewWithID(p, domID)
	})
}
