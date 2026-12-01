package producttabssection

import (
	"fmt"
	"html"
	"strings"

	"go_wp/internal/builder/extensions/productspecs"
	"go_wp/pkg/builder/core"
	"go_wp/pkg/richtext"
)

type TabPanelView struct {
	ID       string
	Title    string
	BodyHTML string
}

type View struct {
	NavStyle        string
	IsAccordion     bool
	MobileAccordion bool
	Empty           bool
	Panels          []TabPanelView
}

func BuildView(p *Props, content core.ContentResolver) (View, error) {
	if p == nil {
		p = &Props{}
	}
	style := effectiveNavStyle(p)
	view := View{
		NavStyle:        style,
		IsAccordion:     style == NavAccordion,
		MobileAccordion: p.MobileAccordion && style != NavAccordion,
	}
	current := effectiveMode(p) == ModeCurrent
	if current && content == nil {
		return View{}, fmt.Errorf("%w: 请将商品详情选项卡放在商品详情模板中，或切换为静态示例模式", core.ErrIncompleteNode)
	}

	var descHTML, specsHTML string
	if current {
		if rawDesc, err := content.ResolveString("product.description"); err == nil && strings.TrimSpace(rawDesc) != "" {
			descHTML = core.AbsolutizeInternalLinks(richtext.RichTextHTML(strings.TrimSpace(rawDesc)))
		}
		if rawSpecs, err := content.ResolveString("product.specs"); err == nil && strings.TrimSpace(rawSpecs) != "" {
			specsHTML = renderSpecsHTML(productspecs.ParseSpecRows(strings.TrimSpace(rawSpecs)))
		}
	}

	for i, item := range p.Tabs {
		title := strings.TrimSpace(item.Title)
		if title == "" {
			continue
		}
		src := strings.TrimSpace(item.Source)
		if src == "" {
			src = SourceCustom
		}
		var body string
		switch {
		case current && src == SourceDescription:
			body = descHTML
		case current && src == SourceSpecs:
			body = specsHTML
		default:
			if strings.TrimSpace(item.Content) != "" {
				body = core.AbsolutizeInternalLinks(richtext.RichTextHTML(strings.TrimSpace(item.Content)))
			}
		}
		if strings.TrimSpace(body) == "" {
			continue
		}
		view.Panels = append(view.Panels, TabPanelView{
			ID:       fmt.Sprintf("tab-%d", i+1),
			Title:    title,
			BodyHTML: body,
		})
	}
	if len(view.Panels) == 0 {
		view.Empty = true
	}
	return view, nil
}

func renderSpecsHTML(rows []productspecs.SpecRow) string {
	if len(rows) == 0 {
		return ""
	}
	var b strings.Builder
	b.WriteString(`<dl class="sky-pts-specs">`)
	for _, r := range rows {
		b.WriteString(`<div class="sky-pts-spec-row"><dt>`)
		b.WriteString(html.EscapeString(r.Name))
		b.WriteString(`</dt><dd>`)
		b.WriteString(html.EscapeString(r.Value))
		b.WriteString(`</dd></div>`)
	}
	b.WriteString(`</dl>`)
	return b.String()
}

func (v View) DeclareFeatures() (attrs, classes []string) {
	if v.Empty || v.IsAccordion {
		return nil, nil
	}
	return []string{"data-product-tabs"}, nil
}

func nodeViewOf(node *core.Node, topLevel bool, ctx *core.RenderContext) (*core.NodeView, error) {
	return core.ContentAtomViewOf(node, topLevel, ctx, Type, "product_tabs_section", CompileCSS, BuildView)
}
