package pager

import (
	"fmt"
	json "go_wp/pkg/jsonx"
	"strconv"
	"strings"

	"go_wp/pkg/builder/core"
)

type PageItem struct {
	// Num 为 -1 表示省略号。
	Num     int
	Text    string
	Href    string
	Current bool
	Ellipsis bool
}

type View struct {
	Pages    []PageItem
	PrevHref string
	NextHref string
	PrevText string
	NextText string
	HasPrev  bool
	HasNext  bool
	BaseURL  string
}

func CompileCSS(id string, p *Props, b *core.CSSBuckets) { compileCSS(id, p, b) }

func hrefOf(base string, page int) string {
	if base == "" {
		return ""
	}
	return base + strconv.Itoa(page)
}

func BuildView(p *Props) View {
	total := p.Total
	if total < 1 {
		total = 1
	}
	cur := p.Current
	if cur < 1 {
		cur = 1
	}
	if cur > total {
		cur = total
	}
	base := strings.TrimSpace(p.BaseURL)
	pages := make([]PageItem, 0, len(window(total, cur)))
	for _, n := range window(total, cur) {
		if n == -1 {
			pages = append(pages, PageItem{Num: -1, Text: "…", Ellipsis: true})
			continue
		}
		pages = append(pages, PageItem{Num: n, Text: strconv.Itoa(n), Href: hrefOf(base, n), Current: n == cur})
	}
	prev := strings.TrimSpace(p.PrevText)
	if prev == "" {
		prev = "上一页"
	}
	next := strings.TrimSpace(p.NextText)
	if next == "" {
		next = "下一页"
	}
	return View{
		Pages: pages, PrevText: prev, NextText: next,
		PrevHref: hrefOf(base, cur-1), NextHref: hrefOf(base, cur+1),
		HasPrev: cur > 1, HasNext: cur < total, BaseURL: base,
	}
}

func nodeViewOf(node *core.Node, topLevel bool, ctx *core.RenderContext) (*core.NodeView, error) {
	var p Props
	if len(node.Props) > 0 {
		if err := json.Unmarshal(node.Props, &p); err != nil {
			return nil, fmt.Errorf("节点 %s props 反序列化失败: %w", node.ID, err)
		}
	}
	classes := core.AdvancedClasses(node, &p, ctx, CompileCSS)
	view := BuildView(&p)
	core.ApplyI18n(&view, ctx)
	return &core.NodeView{Type: Type, Template: "pager", NodeID: node.ID,
		Classes: strings.Join(classes, " "), TopLevel: topLevel, Props: p, V: view}, nil
}
