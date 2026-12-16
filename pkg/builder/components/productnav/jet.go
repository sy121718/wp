package productnav

import (
	"fmt"
	json "go_wp/pkg/jsonx"
	"strings"

	"go_wp/pkg/builder/core"
)

type NeighborProduct struct {
	Title string `json:"title"`
	Href  string `json:"url"`
	Thumb string `json:"thumb"`
}

type View struct {
	HomeLabel string
	HomeHref  string
	Category  string
	Title     string

	HasPrev bool
	Prev    NeighborProduct
	HasNext bool
	Next    NeighborProduct
}

func BuildView(p *Props, content core.ContentResolver) (View, error) {
	if p == nil {
		p = &Props{}
	}
	view := View{
		HomeLabel: strings.TrimSpace(p.HomeLabel),
		HomeHref:  safeHref(p.HomeURL, "/"),
	}
	if effectiveMode(p) == ModeCurrent {
		if content == nil {
			return View{}, fmt.Errorf("%w: 请将商品导航放在商品详情模板中，或切换为静态示例模式", core.ErrIncompleteNode)
		}
		if t, err := content.ResolveString("product.name"); err == nil {
			view.Title = strings.TrimSpace(t)
		}
		if c, err := content.ResolveString("product.categoryName"); err == nil {
			view.Category = strings.TrimSpace(c)
		}
		if prev, ok := resolveNeighbor(content, "product.prevProduct"); ok {
			view.HasPrev = true
			view.Prev = prev
		}
		if next, ok := resolveNeighbor(content, "product.nextProduct"); ok {
			view.HasNext = true
			view.Next = next
		}
	} else {
		view.Category = strings.TrimSpace(p.DemoCategory)
		view.Title = strings.TrimSpace(p.DemoTitle)
		if t := strings.TrimSpace(p.DemoPrevTitle); t != "" {
			view.HasPrev = true
			view.Prev = NeighborProduct{Title: t, Href: "#", Thumb: strings.TrimSpace(p.DemoPrevThumb)}
		}
		if t := strings.TrimSpace(p.DemoNextTitle); t != "" {
			view.HasNext = true
			view.Next = NeighborProduct{Title: t, Href: "#", Thumb: strings.TrimSpace(p.DemoNextThumb)}
		}
	}
	if !p.ShowThumbs {
		view.Prev.Thumb = ""
		view.Next.Thumb = ""
	}
	return view, nil
}

func resolveNeighbor(content core.ContentResolver, field string) (NeighborProduct, bool) {
	raw, err := content.ResolveString(field)
	if err != nil || strings.TrimSpace(raw) == "" {
		return NeighborProduct{}, false
	}
	var item NeighborProduct
	if err := json.Unmarshal([]byte(raw), &item); err != nil {
		return NeighborProduct{}, false
	}
	item.Title = strings.TrimSpace(item.Title)
	item.Href = safeHref(item.Href, "#")
	item.Thumb = strings.TrimSpace(item.Thumb)
	if item.Title == "" {
		return NeighborProduct{}, false
	}
	return item, true
}

func nodeViewOf(node *core.Node, topLevel bool, ctx *core.RenderContext) (*core.NodeView, error) {
	return core.ContentAtomViewOf(node, topLevel, ctx, Type, "product_nav", CompileCSS, BuildView)
}
