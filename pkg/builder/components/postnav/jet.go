package postnav

import (
	"fmt"
	json "go_wp/pkg/jsonx"
	"strings"

	"go_wp/pkg/builder/core"
)

type NavLink struct {
	Title string `json:"title"`
	Href  string `json:"url"`
	Thumb string `json:"thumb"`
}

type View struct {
	HasPrev   bool
	PrevLabel string
	Prev      NavLink

	HasNext   bool
	NextLabel string
	Next      NavLink

	ShowThumb bool
	Empty     bool
}

func BuildView(p *Props, content core.ContentResolver) (View, error) {
	if p == nil {
		p = &Props{}
	}
	view := View{
		ShowThumb: p.ShowThumb,
		PrevLabel: strings.TrimSpace(p.PrevLabel),
		NextLabel: strings.TrimSpace(p.NextLabel),
	}
	if effectiveMode(p) == ModeCurrent {
		if content == nil {
			return View{}, fmt.Errorf("%w: 请将上下篇导航放在文章详情模板中，或切换为静态示例模式", core.ErrIncompleteNode)
		}
		if prev, ok := resolveNeighbor(content, "article.prevPost"); ok {
			view.HasPrev = true
			view.Prev = prev
		}
		if next, ok := resolveNeighbor(content, "article.nextPost"); ok {
			view.HasNext = true
			view.Next = next
		}
	} else {
		if title := strings.TrimSpace(p.DemoPrevTitle); title != "" {
			view.HasPrev = true
			view.Prev = NavLink{
				Title: title,
				Href:  safeHref(p.DemoPrevURL),
				Thumb: strings.TrimSpace(p.DemoPrevThumb),
			}
		}
		if title := strings.TrimSpace(p.DemoNextTitle); title != "" {
			view.HasNext = true
			view.Next = NavLink{
				Title: title,
				Href:  safeHref(p.DemoNextURL),
				Thumb: strings.TrimSpace(p.DemoNextThumb),
			}
		}
	}
	if !view.ShowThumb {
		view.Prev.Thumb = ""
		view.Next.Thumb = ""
	}
	if !view.HasPrev && !view.HasNext {
		view.Empty = true
	}
	return view, nil
}

func resolveNeighbor(content core.ContentResolver, field string) (NavLink, bool) {
	raw, err := content.ResolveString(field)
	if err != nil || strings.TrimSpace(raw) == "" {
		return NavLink{}, false
	}
	var link NavLink
	if err := json.Unmarshal([]byte(raw), &link); err != nil {
		return NavLink{}, false
	}
	link.Title = strings.TrimSpace(link.Title)
	link.Href = safeHref(link.Href)
	link.Thumb = strings.TrimSpace(link.Thumb)
	if link.Title == "" || link.Href == "" {
		return NavLink{}, false
	}
	return link, true
}

func nodeViewOf(node *core.Node, topLevel bool, ctx *core.RenderContext) (*core.NodeView, error) {
	return core.ContentAtomViewOf(node, topLevel, ctx, Type, "post_nav", CompileCSS, BuildView)
}
