package cardstack

import (
	"fmt"
	"sort"
	"strconv"
	"strings"

	"go_wp/pkg/builder/core"
)

type CardView struct {
	Label string

	Title    string
	Text     string
	Meta     string
	Image    string
	Href     string
	LinkText string
	HasImage bool
	HasTitle bool
	HasText  bool
	HasMeta  bool
	HasHref  bool
}

type View struct {
	Cards []CardView

	HasContent bool

	Collection bool

	Drag bool

	Deck bool

	Hover bool

	Flipbook bool

	HoverManual bool

	DeckIndex int

	DeckLoop bool

	DeckStage bool

	Empty bool

	EmptyText string

	HideEmpty bool

	LinkText string

	Slide bool

	PageTotal int

	DeckVertical bool

	DeckArrows bool

	PrevIcon  string
	NextIcon  string
	CloseIcon string

	PrevIconSVG  string
	NextIconSVG  string
	CloseIconSVG string

	CardNodes    [][]*core.NodeView
	HasCardNodes bool

	DeckClickNext bool

	ZoomGroup string
	Zoom      bool

	ListSemantics bool

	HasListPageLink  bool
	ListPageLinkHref string
	ListPageLinkText string
	ListPageNewTab   bool
}

func zoomGroup(nodeID string) string { return "sky-cardstack-zoom-" + nodeID }

func IsCollection(p *Props) bool { return collectionSource(p) != "" }

func CollectionItems(node *core.Node, p *Props, ctx *core.RenderContext) ([]map[string]any, error) {
	return resolveItems(node, p, ctx)
}

func BuildView(node *core.Node, p *Props, ctx *core.RenderContext) (View, error) {
	trigger := effectiveTrigger(p)
	hover := trigger == TriggerHover
	shape := effectiveShape(p)
	flipbook := hover && shape == ShapeFlipbook
	hoverManual := hover && !flipbook && isTactileShape(shape)
	drag := trigger == TriggerDrag
	deck := trigger == TriggerDeck
	deckStage := deck && p.DeckLayout == "stage"
	slide := trigger == TriggerSlide
	deckVertical := deck && effectiveDeckDirection(p) == "vertical"
	if source := collectionSource(p); source != "" {
		cards, err := collectionCards(node, p, ctx)
		if err != nil {
			return View{}, err
		}
		action, listText, err := collectionListPageLink(node, source, p, ctx)
		if err != nil {
			return View{}, err
		}
		deckIdx := len(cards) / 2
		if deckStage {
			deckIdx = 0
		}
		return View{
			Cards: cards, Collection: true,
			Drag: drag, Deck: deck, Hover: hover, Flipbook: flipbook, HoverManual: hoverManual, DeckIndex: deckIdx, DeckLoop: p.DeckLoop, DeckStage: deckStage,
			Empty: len(cards) == 0, EmptyText: emptyText(p), HideEmpty: p.CollectionEmpty == "hide",
			LinkText: linkText(p), Slide: slide, PageTotal: len(cards),
			DeckVertical: deckVertical, DeckArrows: p.DeckArrows, DeckClickNext: p.DeckClick == deckClickNext,
			ZoomGroup: zoomGroup(ctx.DOMID(node.ID)), Zoom: zoomEnabled(p), ListSemantics: !deck,
			HasListPageLink: action.URL != "", ListPageLinkHref: action.URL, ListPageLinkText: listText, ListPageNewTab: action.NewTab,
		}, nil
	}

	n := cardCount(node, p)
	cards := make([]CardView, n)
	for i := range cards {
		cards[i] = CardView{Label: strconv.Itoa(i + 1)}
	}
	deckIdx := len(cards) / 2
	if deckStage {
		deckIdx = 0
	}
	return View{
		Cards: cards, HasContent: hasContent(node),
		Drag: drag, Deck: deck, Hover: hover, Flipbook: flipbook, HoverManual: hoverManual, DeckIndex: deckIdx, DeckLoop: p.DeckLoop, DeckStage: deckStage,
		Slide: slide, PageTotal: len(cards),
		DeckVertical: deckVertical, DeckArrows: p.DeckArrows, DeckClickNext: p.DeckClick == deckClickNext,
		ZoomGroup: zoomGroup(ctx.DOMID(node.ID)), Zoom: zoomEnabled(p), ListSemantics: !deck,
	}, nil
}

func collectionCards(node *core.Node, p *Props, ctx *core.RenderContext) ([]CardView, error) {
	items, err := resolveItems(node, p, ctx)
	if err != nil {
		return nil, err
	}
	return buildCollectionCards(p, items, ctx.ResolveSiteLink), nil
}

func resolveItems(node *core.Node, p *Props, ctx *core.RenderContext) ([]map[string]any, error) {
	if ctx == nil || ctx.Collection == nil {
		return nil, fmt.Errorf("节点 %s: 编译上下文缺少集合解析器（无法解析内容集合 %q）", node.ID, p.CollectionSource)
	}
	items, err := ctx.Collection.ResolveCollection(ctx.Context, p.CollectionSource, nil)
	if err != nil {
		return nil, fmt.Errorf("节点 %s: 内容集合 %q 解析失败: %w", node.ID, p.CollectionSource, err)
	}
	limit := effectiveCollectionLimit(p)
	if len(items) > limit {
		items = items[:limit]
	}

	if provider, ok := ctx.Collection.(core.CollectionSchemaProvider); ok {
		schemas, serr := provider.CollectionSchemas(ctx.Context)
		if serr == nil {
			if err = checkFieldsAgainstSchema(node.ID, p, schemas); err != nil {
				return nil, err
			}

			// 首条内容可以没有摘要或封面。字段是否合法由目录决定，不能再把首项当成目录。
			return cropBySchema(items, schemas, p), nil
		}
	}
	if err = checkFieldMapping(node.ID, p, items); err != nil {
		return nil, err
	}
	return items, nil
}

func checkFieldsAgainstSchema(nodeID string, p *Props, schemas []core.CollectionSchema) error {
	var schema *core.CollectionSchema
	available := make([]string, 0, len(schemas))
	for i := range schemas {
		available = append(available, schemas[i].Source)
		if schemas[i].Source == p.CollectionSource {
			schema = &schemas[i]
		}
	}
	if schema == nil {
		return fmt.Errorf("节点 %s: 未知集合源 %q（可用：%s）", nodeID, p.CollectionSource, strings.Join(available, "、"))
	}
	allow := make(map[string]bool, len(schema.Fields))
	for _, f := range schema.Fields {
		allow[f] = true
	}
	for _, f := range []struct{ label, name string }{
		{"图片字段", p.CardImageField},
		{"标题字段", p.CardTitleField},
		{"正文字段", p.CardTextField},
		{"附注字段", p.CardMetaField},
		{"链接字段", p.CardLinkField},
	} {
		if f.name == "" {
			continue
		}

		if f.name == "slug" || f.name == "id" || f.name == "revision" {
			continue
		}
		if !allow[f.name] {
			return fmt.Errorf("节点 %s: %s %q 不在集合 %q 的字段白名单内（可用：%s、slug）",
				nodeID, f.label, f.name, p.CollectionSource, strings.Join(schema.Fields, "、"))
		}
	}
	return nil
}

func cropBySchema(items []map[string]any, schemas []core.CollectionSchema, p *Props) []map[string]any {
	var fields []string
	for i := range schemas {
		if schemas[i].Source == p.CollectionSource {
			fields = schemas[i].Fields
		}
	}
	allow := map[string]bool{"slug": true, "id": true, "revision": true}
	for _, f := range fields {
		allow[f] = true
	}
	out := make([]map[string]any, 0, len(items))
	for _, item := range items {
		row := make(map[string]any, len(item))
		for k, v := range item {
			if allow[k] {
				row[k] = v
			}
		}
		out = append(out, row)
	}
	return out
}

func localizedLinkPrefix(prefix string, siteLink func(string) string) string {
	if strings.TrimSpace(prefix) == "" {
		return prefix
	}
	localized := core.SiteLinkOrSame(siteLink, prefix)
	if strings.HasSuffix(prefix, "/") && !strings.HasSuffix(localized, "/") {
		localized += "/"
	}
	return localized
}

func buildCollectionCards(p *Props, items []map[string]any, siteLink func(string) string) []CardView {
	cards := make([]CardView, 0, len(items))

	for _, item := range items {
		title := fieldText(item, p.CardTitleField)
		text := fieldText(item, p.CardTextField)
		meta := fieldText(item, p.CardMetaField)
		image := fieldText(item, p.CardImageField)
		href := ""
		if p.CardLinkField != "" {
			href = strings.TrimSpace(localizedLinkPrefix(p.CardLinkPrefix, siteLink) + fieldText(item, p.CardLinkField))
		}

		cards = append(cards, CardView{
			Label:    strconv.Itoa(len(cards) + 1),
			LinkText: linkText(p),
			Title:    title, HasTitle: title != "",
			Text: text, HasText: text != "",
			Meta: meta, HasMeta: meta != "",
			Image: image, HasImage: image != "",
			Href: href, HasHref: href != "",
		})
	}
	return cards
}

func linkText(p *Props) string {
	return strings.TrimSpace(p.CardLinkText)
}

func emptyText(p *Props) string {
	return strings.TrimSpace(p.CollectionEmptyText)
}

func checkFieldMapping(nodeID string, p *Props, items []map[string]any) error {
	if len(items) == 0 {
		return nil
	}
	sample := items[0]
	keys := make([]string, 0, len(sample))
	for k := range sample {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, f := range []struct{ label, name string }{
		{"图片字段", p.CardImageField},
		{"标题字段", p.CardTitleField},
		{"正文字段", p.CardTextField},
		{"附注字段", p.CardMetaField},
		{"链接字段", p.CardLinkField},
	} {
		if f.name == "" {
			continue
		}
		if _, ok := sample[f.name]; !ok {
			return fmt.Errorf("节点 %s: %s %q 在集合 %q 里不存在（可用字段：%s）",
				nodeID, f.label, f.name, p.CollectionSource, strings.Join(keys, "、"))
		}
	}
	return nil
}

func fieldText(item map[string]any, field string) string {
	if field == "" {
		return ""
	}
	v, ok := item[field]
	if !ok || v == nil {
		return ""
	}
	switch t := v.(type) {
	case string:
		return t
	case []any:
		if len(t) == 0 {
			return ""
		}
		return fieldText(map[string]any{"v": t[0]}, "v")
	case float64:

		if t == float64(int64(t)) {
			return strconv.FormatInt(int64(t), 10)
		}
		return strconv.FormatFloat(t, 'f', -1, 64)
	case bool:
		if t {
			return "是"
		}
		return "否"
	default:
		return fmt.Sprint(t)
	}
}

func (v View) DeclareFeatures() (attrs, classes []string) {
	if v.Hover {
		attrs = append(attrs, "data-cardstack-hover")
	}
	if v.Flipbook {
		attrs = append(attrs, "data-cardstack-flipbook")
	}
	if v.HoverManual {
		attrs = append(attrs, "data-cardstack-hover-manual")
	}
	if v.Slide {
		attrs = append(attrs, "data-cardstack-slide", "data-total")
	}
	if v.Drag {
		attrs = append(attrs, "data-cardstack-drag")
	}
	if v.Deck {
		attrs = append(attrs, "data-cardstack-deck")
		if v.DeckStage {
			attrs = append(attrs, "data-deck-layout")
		}
		if v.DeckClickNext {
			attrs = append(attrs, "data-deck-click")
		}
		if v.DeckLoop {
			attrs = append(attrs, "data-cardstack-loop")
		}
		if v.DeckVertical {
			attrs = append(attrs, "data-cardstack-deck-axis")
		}
	}
	attrs = append(attrs, "data-cardstack-track")
	if v.DeckArrows {
		attrs = append(attrs, "data-cardstack-prev", "data-cardstack-next")
	}
	return attrs, nil
}

func nodeViewOf(node *core.Node, topLevel bool, ctx *core.RenderContext) (*core.NodeView, error) {
	p, err := core.DecodeProps[Props](node.Props)
	if err != nil {
		return nil, err
	}

	base, err := BuildView(node, &p, ctx)
	if err != nil {
		return nil, err
	}
	view := base
	if svg, _ := core.IconSVGClass("chevron-left", "sky-cardstack-arrow-icon"); svg != "" {
		view.PrevIconSVG = svg
	}
	if svg, _ := core.IconSVGClass("chevron-right", "sky-cardstack-arrow-icon"); svg != "" {
		view.NextIconSVG = svg
	}
	if svg, _ := core.IconSVGClass("close", "sky-cardstack-close-icon"); svg != "" {
		view.CloseIconSVG = svg
	}

	var children []*core.NodeView
	isCollection := IsCollection(&p)
	if !isCollection {
		children, err = ctx.BuildChildren(node.Children)
		if err != nil {
			return nil, err
		}
	}

	if isCollection && len(node.Children) > 0 {
		items, ierr := CollectionItems(node, &p, ctx)
		if ierr != nil {
			return nil, ierr
		}
		view.CardNodes = make([][]*core.NodeView, 0, len(items))
		for index, item := range items {
			itemCtx := ctx.RepeatedCopy(node, index)
			itemCtx.Content = core.ItemScope{Inner: ctx.Content, Item: item}
			group, err := itemCtx.BuildChildren(node.Children)
			if err != nil {
				return nil, err
			}
			view.CardNodes = append(view.CardNodes, group)
		}
		view.HasCardNodes = len(view.CardNodes) > 0
	}

	classes := core.AdvancedClasses(node, &p, ctx, func(_ string, props *Props, b *core.CSSBuckets) {
		CompileCSS(node, props, len(base.Cards), b)
	})

	core.DeclareViewFeatures(&view, ctx)

	return &core.NodeView{
		Type:     Type,
		Template: "cardstack",
		NodeID:   node.ID,
		Classes:  strings.Join(classes, " "),
		TopLevel: topLevel,
		Props:    p,
		Children: children,
		V:        view,
	}, nil
}
