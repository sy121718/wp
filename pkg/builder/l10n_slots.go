package builder

import (
	"strings"

	"go_wp/pkg/builder/core"
	"go_wp/pkg/l10n"
)

// 页面级槽位：SEO 元数据不属于任何节点，按固定路径寻址。
const (
	SEOTitleSlot       = "settings/seo/title"
	SEODescriptionSlot = "settings/seo/description"
	SEOOGImageSlot     = "settings/seo/ogImage"

	// PageSlugSlot 是页面本地化 slug 的虚拟槽位：它不进渲染文档，只作为
	// URLResolver 的输入，源语言值取 page.draft_path 的末段。
	PageSlugSlot = "route/slug"
)

// NodeSlots 返回单个节点（不含子节点）的可译槽位。
func NodeSlots(node *core.Node) []l10n.SourceSlot {
	if node == nil || len(node.Props) == 0 {
		return nil
	}
	propsType, ok := core.PropsType(node.Type)
	if !ok {
		return nil
	}
	prefix := core.L10nEntityPath(node.ID)
	slots, err := l10n.SlotsOf(node.Type, prefix, propsType, []byte(node.Props))
	if err != nil {
		return nil
	}
	bound := node.BoundPaths()
	if len(bound) == 0 {
		return slots
	}
	// 动态绑定属性的值归被绑定实体，组件侧不再生成同名槽位。
	out := slots[:0]
	for _, s := range slots {
		rel := strings.TrimPrefix(s.Path, prefix)
		rel = strings.TrimPrefix(rel, string(l10n.PathSeparator))
		if bound[rel] {
			continue
		}
		out = append(out, s)
	}
	return out
}

// RootsSlots 递归收集一组根节点的槽位，含子节点。
func RootsSlots(roots []*core.Node) []l10n.SourceSlot {
	var out []l10n.SourceSlot
	var walk func(nodes []*core.Node)
	walk = func(nodes []*core.Node) {
		for _, n := range nodes {
			if n == nil {
				continue
			}
			out = append(out, NodeSlots(n)...)
			walk(n.Children)
		}
	}
	walk(roots)
	return out
}

// PageSlots 返回页面实体的全部槽位：SEO 元数据 + 所有组件节点。
func PageSlots(p *Page) []l10n.SourceSlot {
	if p == nil {
		return nil
	}
	out := make([]l10n.SourceSlot, 0, 4)
	if title := p.Settings.SEO.Title; title != "" {
		out = append(out, l10n.SourceSlot{Path: SEOTitleSlot, Text: title, Kind: l10n.KindPlain})
	}
	if desc := p.Settings.SEO.Description; desc != "" {
		out = append(out, l10n.SourceSlot{Path: SEODescriptionSlot, Text: desc, Kind: l10n.KindText})
	}
	if og := p.Settings.SEO.OGImage; og != "" {
		out = append(out, l10n.SourceSlot{Path: SEOOGImageSlot, Text: og, Kind: l10n.KindMedia})
	}
	return append(out, RootsSlots(p.Root)...)
}
