package productlist

import (
	"net/url"
	"sort"
	"strconv"
	"strings"

	"go_wp/pkg/builder/core"
	"go_wp/pkg/pagination"
)

func buildFilterSections(p *Props, lc linkContext, view *View) []FilterSection {
	if p == nil {
		return nil
	}
	wanted := map[string]bool{}
	for _, name := range splitList(p.Filters) {
		wanted[name] = true
	}
	if len(wanted) == 0 {
		return nil
	}
	options := view.FilterOptions
	sections := make([]FilterSection, 0, 4)

	if wanted["categories"] && len(options.Categories) > 0 {
		view.ShowCategories = true

		selected := selectedIDs(p.FilterCategoryIDs, p.FilterCategoryID)
		childrenOf := childrenIndex(options.Categories)

		multi := strings.TrimSpace(p.CategoryMulti) != "off"
		section := FilterSection{Kind: "categories", Render: renderTree, CaretIcon: p.CaretIcon, Multi: multi}
		for _, item := range options.Categories {
			override := url.Values{}

			if multi {
				override.Set(filterKeyCategoryIDs, strings.Join(cascadeSelection(item.ID, selected, childrenOf), ","))
			} else if selected[item.ID] {
				override.Set(filterKeyCategoryIDs, "")
			} else {
				override.Set(filterKeyCategoryIDs, strings.Join(cascadeSelection(item.ID, map[string]bool{}, childrenOf), ","))
			}

			override.Set(filterKeyCategoryID, "")
			override.Set("page", "")
			section.Options = append(section.Options, controlOption(lc, item.Name, selected[item.ID], override))
		}
		byID := make(map[string]ControlOption, len(section.Options))
		for i, item := range options.Categories {
			byID[item.ID] = section.Options[i]
		}
		icon := p.CaretIcon
		if icon == "" {
			icon = "chevron-right"
		}
		if icon != "none" {
			section.CaretSVG, _ = core.IconSVGClass(icon, "sky-product-list-node-caret")
		}
		section.Tree = buildFilterTree(options.Categories, selected, childrenOf, byID, multi)
		sections = append(sections, section)
	}

	if wanted["brands"] && len(options.Brands) > 0 {
		view.ShowBrands = true
		selected := selectedIDs(p.FilterBrandIDs, p.FilterBrandID)
		section := FilterSection{Kind: "brands", Render: renderButtons}
		for _, item := range options.Brands {
			override := url.Values{}
			override.Set(filterKeyBrandIDs, strings.Join(toggleID(selected, item.ID), ","))
			override.Set(filterKeyBrandID, "")
			override.Set("page", "")
			section.Options = append(section.Options, controlOption(lc, item.Name, selected[item.ID], override))
		}
		sections = append(sections, section)
	}

	if wanted["tags"] && len(options.Tags) > 0 {
		view.ShowTags = true
		selected := selectedIDs(p.FilterTagIDs, p.FilterTagID)
		section := FilterSection{Kind: "tags", Render: renderButtons}
		for _, item := range options.Tags {
			override := url.Values{}
			override.Set(filterKeyTagIDs, strings.Join(toggleID(selected, item.ID), ","))
			override.Set(filterKeyTagID, "")
			override.Set("page", "")
			section.Options = append(section.Options, controlOption(lc, item.Name, selected[item.ID], override))
		}
		sections = append(sections, section)
	}

	if wanted["attributes"] {

		current := parseQuery(lc.pushQuery)
		for _, group := range options.Attributes {
			if len(group.Values) == 0 {
				continue
			}
			view.ShowAttributes = true
			selected := selectedIDs(current.Get(optionFilterPrefix+group.Key), "")
			section := FilterSection{Title: group.Name, Kind: "attributes", Render: renderButtons}
			for _, value := range group.Values {
				override := url.Values{}
				override.Set("option."+group.Key, strings.Join(toggleKey(selected, value.Key), ","))
				override.Set("page", "")
				section.Options = append(section.Options, controlOption(lc, value.Name, selected[value.Key], override))
			}
			sections = append(sections, section)
		}
	}
	return sections
}

type ControlOption struct {
	Label string

	Active bool

	Disabled bool

	DisabledHint string

	Href string

	ActionQuery string

	PushURL string
}

type FilterSection struct {
	Title string

	Kind string

	Render string

	Options []ControlOption

	Tree []TreeItem

	CaretIcon string
	CaretSVG  string

	Multi bool
}

type TreeItem struct {
	Option ControlOption

	ID      string
	Subtree string

	Depth int

	State string

	Children []TreeItem
	Open     bool
}

const (
	stateAll = "all"

	statePartial = "partial"

	stateNone = "none"
)

func buildFilterTree(options []core.CollectionFilterChoice, selected map[string]bool, childrenOf map[string][]string, opts map[string]ControlOption, multi bool) []TreeItem {
	if len(options) == 0 {
		return nil
	}
	byID := make(map[string]core.CollectionFilterChoice, len(options))
	for _, opt := range options {
		if opt.ID != "" {
			byID[opt.ID] = opt
		}
	}
	children := map[string][]core.CollectionFilterChoice{}
	roots := make([]core.CollectionFilterChoice, 0, len(options))
	for _, opt := range options {

		_, parentKnown := byID[opt.ParentID]
		if opt.ParentID == "" || opt.ID == opt.ParentID || !parentKnown {
			roots = append(roots, opt)
			continue
		}
		children[opt.ParentID] = append(children[opt.ParentID], opt)
	}
	// 层级和选中状态用于同一份可访问的原生分类树，标记由模板递归渲染。
	var walk func(opt core.CollectionFilterChoice, depth int) TreeItem
	walk = func(opt core.CollectionFilterChoice, depth int) TreeItem {
		subtree := append([]string{opt.ID}, collectSubtree(opt.ID, childrenOf)...)
		item := TreeItem{
			Option: opts[opt.ID], ID: opt.ID, Subtree: strings.Join(subtree, ","),
			Depth: depth, State: stateNone, Open: selected[opt.ID],
		}
		all := selected[opt.ID]
		if depth < maxFilterTreeDepth {
			for _, child := range children[opt.ID] {
				sub := walk(child, depth+1)
				item.Children = append(item.Children, sub)
				all = all && sub.State == stateAll
				item.Open = item.Open || sub.Open
			}
		}
		switch {
		case all || !multi && selected[opt.ID]:
			item.State = stateAll
		case multi && item.Open:
			item.State = statePartial
		}
		return item
	}
	out := make([]TreeItem, 0, len(roots))
	for _, root := range roots {
		out = append(out, walk(root, 0))
	}
	return out
}

const (
	renderTree = "tree"

	renderButtons = "buttons"
)

const maxFilterTreeDepth = 5

func cascadeSelection(clicked string, selected map[string]bool, childrenOf map[string][]string) []string {
	next := make(map[string]bool, len(selected)+4)
	for id := range selected {
		next[id] = true
	}
	if next[clicked] {
		delete(next, clicked)
		for _, id := range collectSubtree(clicked, childrenOf) {
			delete(next, id)
		}
	} else {
		next[clicked] = true
		for _, id := range collectSubtree(clicked, childrenOf) {
			next[id] = true
		}
	}
	out := make([]string, 0, len(next))
	for id := range next {
		out = append(out, id)
	}
	sort.Strings(out)
	return out
}

func collectSubtree(root string, childrenOf map[string][]string) []string {
	out := make([]string, 0, 4)
	seen := map[string]bool{root: true}
	var walk func(id string)
	walk = func(id string) {
		for _, child := range childrenOf[id] {
			if seen[child] {
				continue
			}
			seen[child] = true
			out = append(out, child)
			walk(child)
		}
	}
	walk(root)
	return out
}

func childrenIndex(options []core.CollectionFilterChoice) map[string][]string {
	known := make(map[string]bool, len(options))
	for _, opt := range options {
		known[opt.ID] = true
	}
	out := make(map[string][]string, len(options))
	for _, opt := range options {

		if opt.ParentID == "" || opt.ID == opt.ParentID || !known[opt.ParentID] {
			continue
		}
		out[opt.ParentID] = append(out[opt.ParentID], opt.ID)
	}
	return out
}

func subtreeFullySelected(id string, selected map[string]bool, childrenOf map[string][]string) bool {
	sub := collectSubtree(id, childrenOf)
	if len(sub) == 0 {
		return selected[id]
	}
	for _, child := range sub {
		if !selected[child] {
			return false
		}
	}
	return true
}

func subtreeAnySelected(id string, selected map[string]bool, childrenOf map[string][]string) bool {
	for _, child := range collectSubtree(id, childrenOf) {
		if selected[child] {
			return true
		}
	}
	return false
}

func selectedIDs(multi, single string) map[string]bool {
	out := map[string]bool{}
	for _, id := range splitList(multi) {
		out[id] = true
	}
	if len(out) == 0 {
		if id := strings.TrimSpace(single); id != "" {
			out[id] = true
		}
	}
	return out
}

func toggleID(selected map[string]bool, id string) []string {
	next := make([]string, 0, len(selected)+1)
	for cur := range selected {
		if cur != id {
			next = append(next, cur)
		}
	}
	if !selected[id] {
		next = append(next, id)
	}
	sort.Strings(next)
	return next
}

func toggleKey(selected map[string]bool, key string) []string {
	return toggleID(selected, key)
}

func buildSortOptions(p *Props, lc linkContext, view *View) []ControlOption {
	current := effectiveOrder(p)
	type item struct{ key, label string }
	items := []item{
		{OrderDefault, "默认排序"},
		{OrderNewest, "最新上架"},
		{OrderOldest, "最早上架"},

		{OrderRatingDesc, "评分最高"},

		{OrderPriceAsc, "价格从低到高"},
		{OrderPriceDesc, "价格从高到低"},
	}
	out := make([]ControlOption, 0, len(items)+1)
	for _, it := range items {
		override := url.Values{}
		if it.key == OrderDefault {
			override.Set("orderBy", "")
		} else {
			override.Set("orderBy", it.key)
		}
		override.Set("page", "")
		out = append(out, controlOption(lc, it.label, current == it.key, override))
	}

	out = append(out, ControlOption{
		Label: "按热度", Active: false, Disabled: true,
		DisabledHint: "需要销量或浏览数据（订单域落地后接入）",
	})
	view.ShowSort = true
	return out
}

func buildPageSizeOptions(p *Props, lc linkContext, view *View) []ControlOption {
	current := EffectivePageSize(p)
	sizes := []int{20, 40, 60}
	out := make([]ControlOption, 0, len(sizes))
	for _, size := range sizes {
		override := url.Values{}
		override.Set("pageSize", strconv.Itoa(size))
		override.Set("page", "")
		out = append(out, controlOption(lc, strconv.Itoa(size)+" 条", current == size, override))
	}
	view.ShowPageSize = true
	return out
}

func buildColumnOptions(p *Props, lc linkContext, view *View) []ControlOption {
	current := effectiveColumns(p)
	list := effectiveLayout(p) == LayoutList
	out := []ControlOption{controlOption(lc, LayoutList, list, url.Values{"layout": {LayoutList}})}
	// 同一组入口保留常用列数和作者任一断点设定的列数。
	counts := [13]bool{2: true, 3: true, 4: true}
	for _, value := range []string{p.Columns, p.ColumnsTablet, p.ColumnsMobile} {
		if n := columnCount(value); n > 0 {
			counts[n] = true
		}
	}
	for n, show := range counts {
		if !show {
			continue
		}
		key := strconv.Itoa(n)
		override := url.Values{"layout": {LayoutGrid}, "columns": {key}}
		out = append(out, controlOption(lc, key, !list && current == key, override))
	}
	view.ShowColumns = true
	return out
}

func buildOnSaleOptions(p *Props, lc linkContext, view *View) []ControlOption {
	active := strings.TrimSpace(p.OnlyOnSale) == "on"
	override := url.Values{}
	if active {
		override.Set("onSale", "")
	} else {
		override.Set("onSale", "true")
	}
	override.Set("page", "")
	view.ShowOnSale = true
	return []ControlOption{controlOption(lc, "只看在售", active, override)}
}

func buildPriceSection(p *Props, lc linkContext, view *View) {
	ranges := splitList(p.PriceRanges)
	slider := priceSliderVisible(p, ranges)
	currentMin, currentMax := currentPriceFilter(p)

	options := make([]ControlOption, 0, len(ranges))
	for _, raw := range ranges {
		rng, label, err := ParsePriceRange(raw)
		if err != nil {
			continue
		}
		active := priceRangeActive(rng, currentMin, currentMax)
		override := url.Values{}
		if active {

			override.Set("minPrice", "")
			override.Set("maxPrice", "")
		} else {
			override.Set("minPrice", trimNumber(rng.Min))
			if rng.Max != nil {
				override.Set("maxPrice", trimNumber(*rng.Max))
			} else {
				override.Set("maxPrice", "")
			}
		}
		override.Set("page", "")
		options = append(options, controlOption(lc, label, active, override))
	}
	if len(options) == 0 && !slider {
		return
	}
	view.HasPriceSection = true
	view.PriceOptions = options
	if !slider {
		return
	}

	boundMin, boundMax, err := EffectivePriceBounds(p)
	if err != nil {
		boundMin, boundMax = 0, 1000
	}
	view.ShowPriceSlider = true
	view.PriceBoundMin = trimNumber(boundMin)
	view.PriceBoundMax = trimNumber(boundMax)

	view.PriceFromValue = trimNumber(boundMin)
	view.PriceToValue = trimNumber(boundMax)
	if currentMin != nil {
		view.PriceFromValue = trimNumber(*currentMin)
	}
	if currentMax != nil {
		view.PriceToValue = trimNumber(*currentMax)
	}

}

func priceSliderVisible(p *Props, ranges []string) bool {
	if !PriceSliderEnabled(p) {
		return false
	}
	return len(ranges) > 0 || (p != nil && (p.PriceSlider == "on" || p.PriceBounds != "" || p.FilterMinPrice != "" || p.FilterMaxPrice != ""))
}

func currentPriceFilter(p *Props) (min, max *float64) {
	if p == nil {
		return nil, nil
	}
	if v, err := strconv.ParseFloat(strings.TrimSpace(p.FilterMinPrice), 64); err == nil && strings.TrimSpace(p.FilterMinPrice) != "" {
		min = &v
	}
	if v, err := strconv.ParseFloat(strings.TrimSpace(p.FilterMaxPrice), 64); err == nil && strings.TrimSpace(p.FilterMaxPrice) != "" {
		max = &v
	}
	return min, max
}

func priceRangeActive(rng PriceRange, min, max *float64) bool {
	if min == nil || *min != rng.Min {
		return false
	}
	if rng.Max == nil {
		return max == nil
	}
	return max != nil && *max == *rng.Max
}

func trimNumber(v float64) string {
	return strconv.FormatFloat(v, 'f', -1, 64)
}

func buildRatingSection(p *Props, lc linkContext, view *View) {
	scores := splitList(p.RatingOptions)
	if len(scores) == 0 {
		return
	}
	current := strings.TrimSpace(p.FilterMinRating)
	options := make([]ControlOption, 0, len(scores))
	for _, raw := range scores {
		score := strings.TrimSpace(raw)
		active := current != "" && current == score
		override := url.Values{}
		if active {
			override.Set("minRating", "")
		} else {
			override.Set("minRating", score)
		}
		override.Set("page", "")
		options = append(options, controlOption(lc, "≥ "+score+" 星", active, override))
	}
	view.HasRatingSection = true
	view.RatingOptions = options
}

func controlOption(lc linkContext, label string, active bool, override url.Values) ControlOption {
	return ControlOption{
		Label:  label,
		Active: active,

		Href:        lc.fallbackHref(override),
		ActionQuery: override.Encode(),
		PushURL:     lc.pushURL(override),
	}
}

func pageOverride(page int) url.Values {
	v := url.Values{}
	v.Set("page", strconv.Itoa(page))
	return v
}

type catalogPageItem struct {
	Gap  bool
	Link ControlOption
}

func (v *View) setPager(lc linkContext, pg pagination.Page) {
	v.Page, v.TotalPages = pg.Page, pg.Pages
	v.HasPrev, v.HasNext = pg.HasPrev, pg.HasNext
	v.PrevPage, v.NextPage = pg.PrevPage, pg.NextPage
	if pg.HasPrev {
		v.PrevLink = controlOption(lc, "", false, pageOverride(pg.PrevPage))
	}
	if pg.HasNext {
		v.NextLink = controlOption(lc, "", false, pageOverride(pg.NextPage))
	}
	for _, it := range pg.Items {
		item := catalogPageItem{Gap: it.Gap}
		if !it.Gap {
			item.Link = controlOption(lc, strconv.Itoa(it.Page), it.Current, pageOverride(it.Page))
		}
		v.PageItems = append(v.PageItems, item)
	}
}
