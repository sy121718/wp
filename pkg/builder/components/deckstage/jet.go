package deckstage

import (
	"fmt"
	"strconv"
	"strings"

	"go_wp/pkg/builder/core"
)

type ViewItem struct {
	Index      int
	NumText    string
	Off        int
	Abs        int
	Side       string
	Title      string
	Subtitle   string
	Category   string
	Desc       string
	Cover      string
	Image      core.ImageCandidates
	FetchHigh  bool
	Badge      string
	Meta       string
	ButtonText string
	Href       string
	HasCover   bool
	HasSub     bool
	HasCat     bool
	HasDesc    bool
	HasBadge   bool
	HasMeta    bool
	HasHref    bool
}

type CategoryView struct {
	Name  string
	Label string
	Count int
}

type View struct {
	Items      []ViewItem
	Categories []CategoryView
	TotalText  string
	ShowFilter bool
	ShowCount  bool
	ShowArrows bool
	Loop       bool
	Empty      bool
	HideEmpty  bool
	EmptyText  string
	PrevSVG    string
	NextSVG    string
}

func (v View) DeclareFeatures() (attrs, classes []string) {
	attrs = append(attrs, "data-deckstage")
	if v.Loop {
		attrs = append(attrs, "data-ds-loop")
	}
	if len(v.Items) > 0 {
		attrs = append(attrs, "data-ds-card", "data-ds-side", "data-ds-cat", "data-ds-panel")
	}
	if v.ShowCount && !v.Empty {
		attrs = append(attrs, "data-ds-cur", "data-ds-total")
	}
	if v.ShowArrows && len(v.Items) > 1 {
		attrs = append(attrs, "data-ds-prev", "data-ds-next")
	}
	if v.ShowFilter && len(v.Categories) >= 2 {
		attrs = append(attrs, "data-ds-filter", "data-ds-filter-bar")
	}
	for _, item := range v.Items {
		if item.HasHref {
			return attrs, []string{"btn", "btn-primary"}
		}
	}
	return attrs, nil
}

func BuildView(node *core.Node, p *Props, ctx *core.RenderContext) (View, error) {
	var rawItems []Item
	if src := collectionSource(p); src != "" {
		resolved, err := resolveCollectionItems(node, p, ctx, src)
		if err != nil {
			return View{}, err
		}
		rawItems = resolved
	} else {
		rawItems = p.Items
	}

	items := make([]ViewItem, 0, len(rawItems))
	catCounts := map[string]int{}
	catOrder := make([]string, 0)
	for _, it := range rawItems {
		title := strings.TrimSpace(it.Title)
		if title == "" {
			continue
		}
		sub := strings.TrimSpace(it.Subtitle)
		cat := strings.TrimSpace(it.Category)
		desc := strings.TrimSpace(it.Desc)
		cover := strings.TrimSpace(it.Cover)
		if !core.IsSafeMediaURL(cover) {
			cover = ""
		}
		badge := strings.TrimSpace(it.Badge)
		meta := strings.TrimSpace(it.Meta)
		btnText := strings.TrimSpace(it.ButtonText)
		href := strings.TrimSpace(it.Link)
		if href != "" && ctx != nil {
			href = ctx.ResolveSiteLink(href)
		}
		if cat != "" {
			if catCounts[cat] == 0 {
				catOrder = append(catOrder, cat)
			}
			catCounts[cat]++
		}
		idx := len(items)
		side := "active"
		if idx > 0 {
			side = "next"
		}
		items = append(items, ViewItem{
			Index:      idx,
			NumText:    fmt.Sprintf("%02d", idx+1),
			Off:        idx,
			Abs:        idx,
			Side:       side,
			Title:      title,
			Subtitle:   sub,
			Category:   cat,
			Desc:       desc,
			Cover:      cover,
			Badge:      badge,
			Meta:       meta,
			ButtonText: btnText,
			Href:       href,
			HasCover:   cover != "",
			HasSub:     sub != "",
			HasCat:     cat != "",
			HasDesc:    desc != "",
			HasBadge:   badge != "",
			HasMeta:    meta != "",
			HasHref:    href != "",
		})
	}

	if err := prepareCovers(items, p, ctx); err != nil {
		return View{}, fmt.Errorf("节点 %s 叠卡封面候选: %w", node.ID, err)
	}

	cats := make([]CategoryView, 0, len(catOrder))
	for _, name := range catOrder {
		cats = append(cats, CategoryView{
			Name:  name,
			Label: name,
			Count: catCounts[name],
		})
	}

	prevSVG, _ := core.IconSVGClass("chevron-left", "sky-ds-arrow-icon")
	nextSVG, _ := core.IconSVGClass("chevron-right", "sky-ds-arrow-icon")

	return View{
		Items:      items,
		Categories: cats,
		TotalText:  fmt.Sprintf("%02d", len(items)),
		ShowFilter: p.ShowFilter && len(cats) >= 2,
		ShowCount:  p.ShowCounter,
		ShowArrows: p.ShowArrows && len(items) > 1,
		Loop:       p.Loop,
		Empty:      len(items) == 0,
		HideEmpty:  p.CollectionEmpty == "hide",
		EmptyText:  strings.TrimSpace(p.CollectionEmptyText),
		PrevSVG:    prevSVG,
		NextSVG:    nextSVG,
	}, nil
}

func prepareCovers(items []ViewItem, p *Props, ctx *core.RenderContext) error {
	if ctx == nil || len(items) == 0 {
		return nil
	}
	// 单图探测可能回读原文件。整组只取一次已有的媒体候选，缺失时仍用原封面。
	if ctx.AssetBatchProbe != nil {
		var urls []string
		for i := range items {
			if items[i].HasCover {
				urls = append(urls, items[i].Cover)
			}
		}
		if len(urls) > 0 {
			images, err := ctx.AssetBatchProbe(urls)
			if err != nil {
				return err
			}
			for i := range items {
				items[i].Image = images[items[i].Cover]
			}
		}
	}
	// 显式指定的主图不消耗自动提名，正文后续的叠卡不能再争抢首屏优先级。
	if ctx.FirstContentRoot && ctx.HeroImageClaimed != nil && items[0].HasCover {
		items[0].FetchHigh = ctx.ClaimHeroImage(p.Advanced.HideOn)
	}
	return nil
}

func resolveCollectionItems(node *core.Node, p *Props, ctx *core.RenderContext, source string) ([]Item, error) {
	if ctx == nil || ctx.Collection == nil {
		return nil, fmt.Errorf("节点 %s: 编译上下文缺少集合解析器（无法解析内容集合 %q）", node.ID, source)
	}
	records, err := ctx.Collection.ResolveCollection(ctx.Context, source, nil)
	if err != nil {
		return nil, fmt.Errorf("节点 %s: 内容集合 %q 解析失败: %w", node.ID, source, err)
	}
	limit := effectiveCollectionLimit(p)
	if len(records) > limit {
		records = records[:limit]
	}
	defaultBtn := strings.TrimSpace(p.CardLinkText)
	out := make([]Item, 0, len(records))
	for _, rec := range records {
		title := firstNonEmpty(rec, "title", "name")
		if title == "" {
			continue
		}
		cat := firstNonEmpty(rec, "category_name", "category", "type")
		sub := firstNonEmpty(rec, "subtitle", "slug", "author")
		if sub == "" && cat != "" {
			sub = cat
		}
		desc := firstNonEmpty(rec, "summary", "excerpt", "description", "desc")
		cover := firstNonEmpty(rec, "cover_image", "cover", "image", "thumbnail", "featured_image")
		badge := strings.ToUpper(firstNonEmpty(rec, "badge", "brand", "category_name", "category"))
		meta := firstNonEmpty(rec, "meta", "published_at", "sku", "slug")
		link := firstNonEmpty(rec, "url", "href", "link", "path")
		out = append(out, Item{
			Title:      title,
			Subtitle:   sub,
			Category:   cat,
			Desc:       desc,
			Cover:      cover,
			Badge:      badge,
			Meta:       meta,
			ButtonText: defaultBtn,
			Link:       link,
		})
	}
	return out, nil
}

func firstNonEmpty(m map[string]any, keys ...string) string {
	for _, k := range keys {
		v, ok := m[k]
		if !ok || v == nil {
			continue
		}
		switch t := v.(type) {
		case string:
			if s := strings.TrimSpace(t); s != "" {
				return s
			}
		case float64:
			if t == float64(int64(t)) {
				return strconv.FormatInt(int64(t), 10)
			}
			return strconv.FormatFloat(t, 'f', -1, 64)
		case []any:
			if len(t) > 0 {
				if s, ok := t[0].(string); ok && strings.TrimSpace(s) != "" {
					return strings.TrimSpace(s)
				}
			}
		default:
			if s := strings.TrimSpace(fmt.Sprint(t)); s != "" {
				return s
			}
		}
	}
	return ""
}

func nodeViewOf(node *core.Node, topLevel bool, ctx *core.RenderContext) (*core.NodeView, error) {
	p, err := core.DecodeProps[Props](node.Props)
	if err != nil {
		return nil, fmt.Errorf("节点 %s props 反序列化失败: %w", node.ID, err)
	}
	classes := core.AdvancedClasses(node, &p, ctx, CompileCSS)
	view, err := BuildView(node, &p, ctx)
	if err != nil {
		return nil, err
	}
	core.DeclareViewFeatures(&view, ctx)
	return &core.NodeView{
		Type:     Type,
		Template: "deckstage",
		NodeID:   node.ID,
		Classes:  strings.Join(classes, " "),
		TopLevel: topLevel,
		Props:    p,
		V:        view,
	}, nil
}
