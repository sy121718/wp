package barlist

import (
	"fmt"
	"strconv"
	"strings"

	"go_wp/pkg/builder/core"
)

func CompileCSS(id string, p *Props, b *core.CSSBuckets) {
	compileCSS(id, p, b)
}

type ItemView struct {
	Idx         string
	Label       string
	ValueText   string
	PercentText string
	Href        string
	HasHref     bool
}

type View struct {
	Title       string
	HasTitle    bool
	IsSegment   bool
	ShowPercent bool
	Items       []ItemView
}

func BuildView(p *Props) View {
	return buildViewWithLink(p, nil)
}

func buildViewWithLink(p *Props, siteLink func(string) string) View {
	_, totalVal := computeShares(p.Items)
	items := make([]ItemView, 0, len(p.Items))
	for i, it := range p.Items {
		valText := strings.TrimSpace(it.DisplayValue)
		if valText == "" {
			valText = strconv.FormatFloat(it.Value, 'f', -1, 64)
		}
		var share float64
		if totalVal > 0 {
			share = it.Value * 100 / totalVal
		}
		href := ""
		if u := strings.TrimSpace(it.Href); u != "" {
			href = core.SiteLinkOrSame(siteLink, u)
		}
		items = append(items, ItemView{
			Idx:         strconv.Itoa(i),
			Label:       it.Label,
			ValueText:   valText,
			PercentText: fmt.Sprintf("%.1f%%", share),
			Href:        href,
			HasHref:     href != "",
		})
	}
	title := strings.TrimSpace(p.Title)
	return View{
		Title:       title,
		HasTitle:    title != "",
		IsSegment:   effectiveMode(p.Mode) == ModeSegment,
		ShowPercent: p.ShowPercent,
		Items:       items,
	}
}

func nodeViewOf(node *core.Node, topLevel bool, ctx *core.RenderContext) (*core.NodeView, error) {
	return core.AtomViewOf(node, topLevel, ctx, Type, "barlist", CompileCSS, func(p *Props) View {
		var linkFn func(string) string
		if ctx != nil {
			linkFn = ctx.ResolveSiteLink
		}
		return buildViewWithLink(p, linkFn)
	})
}
