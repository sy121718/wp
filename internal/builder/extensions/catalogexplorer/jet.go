package catalogexplorer

import (
	"fmt"
	"slices"
	"strconv"
	"strings"

	"go_wp/internal/builder/commerceport"
	"go_wp/internal/builder/productkit"
	"go_wp/pkg/builder/core"
	"go_wp/pkg/builder/source"
)

type FilterOption struct {
	Key   string
	Label string
	Count int
}

type ProductItem struct {
	ID           string
	Title        string
	Category     string
	Brand        string
	PriceNum     string
	Price        string
	ComparePrice string
	OnSale       bool
	ImageURL     string
	Href         string
}

type View struct {
	Heading         string
	FilterPos       string
	DefaultCols     string
	ShowPriceFilter bool
	ShowSearch      bool
	ShowSaleOnly    bool
	Categories      []FilterOption
	Brands          []FilterOption
	Items           []ProductItem
	TotalCount      int
}

func BuildView(p *Props, ctx *core.RenderContext) (View, error) {
	if p == nil {
		p = &Props{}
	}
	cur := effectiveCurrency(p)
	view := View{
		Heading:         strings.TrimSpace(p.Heading),
		FilterPos:       effectivePos(p),
		DefaultCols:     effectiveCols(p),
		ShowPriceFilter: p.ShowPriceFilter,
		ShowSaleOnly:    p.ShowSaleOnly,
		ShowSearch:      p.ShowSearch,
	}

	if effectiveMode(p) == ModeStatic {
		view.Categories = []FilterOption{
			{Key: "headphones", Label: "无线耳机", Count: 2},
			{Key: "speakers", Label: "桌面音箱", Count: 2},
			{Key: "dacs", Label: "便携解码", Count: 2},
		}
		view.Brands = []FilterOption{
			{Key: "SONIC", Label: "SONIC", Count: 3},
			{Key: "AUREGON", Label: "AUREGON", Count: 3},
		}
		view.Items = []ProductItem{
			{ID: "p1", Title: "Studio Pro 降噪头戴耳机", Category: "headphones", Brand: "SONIC", PriceNum: "1299", Price: cur + "1299.00", ComparePrice: cur + "1599.00", OnSale: true, ImageURL: "/static/img/placeholder-card.svg", Href: "#"},
			{ID: "p2", Title: "AirBuds 旗舰真无线", Category: "headphones", Brand: "AUREGON", PriceNum: "699", Price: cur + "699.00", OnSale: false, ImageURL: "/static/img/compare-before.svg", Href: "#"},
			{ID: "p3", Title: "Reference 桌面监听音箱", Category: "speakers", Brand: "SONIC", PriceNum: "1899", Price: cur + "1899.00", ComparePrice: cur + "2199.00", OnSale: true, ImageURL: "/static/img/compare-after.svg", Href: "#"},
			{ID: "p4", Title: "Compact 桌面立体声音箱", Category: "speakers", Brand: "AUREGON", PriceNum: "899", Price: cur + "899.00", OnSale: false, ImageURL: "/static/img/placeholder-card.svg", Href: "#"},
			{ID: "p5", Title: "Mini DAC 便携平衡耳放", Category: "dacs", Brand: "SONIC", PriceNum: "459", Price: cur + "459.00", ComparePrice: cur + "529.00", OnSale: true, ImageURL: "/static/img/compare-before.svg", Href: "#"},
			{ID: "p6", Title: "Desktop 平衡解码前级", Category: "dacs", Brand: "AUREGON", PriceNum: "2499", Price: cur + "2499.00", OnSale: false, ImageURL: "/static/img/compare-after.svg", Href: "#"},
		}
		view.TotalCount = len(view.Items)
		return view, nil
	}

	if ctx == nil {
		return View{}, nil
	}
	productDS, _ := commerceport.ProductOf(ctx)
	if productDS == nil && ctx.Collection == nil {
		return View{}, fmt.Errorf("%w: 商城筛选目录缺少商品数据源，请切换为静态示例或在站点工程中预览", core.ErrIncompleteNode)
	}
	resolver := ctx.Collection
	if productDS != nil {
		resolver = productDS
	}
	rows, err := resolver.ResolveCollection(ctx.Context, "content:product", map[string]string{})
	if err != nil {
		return View{}, fmt.Errorf("读取商品目录失败: %w", err)
	}

	catSeen := map[string]int{}
	brandSeen := map[string]int{}
	for _, r := range rows {
		it := toItem(r, cur, ctx.ResolveSiteLink)
		view.Items = append(view.Items, it)
		if it.Category != "" {
			catSeen[it.Category]++
		}
		if it.Brand != "" {
			brandSeen[it.Brand]++
		}
	}

	if provider, ok := filterProvider(ctx); ok && strings.TrimSpace(ctx.ProjectID) != "" {
		if opts, oerr := provider.CollectionFilterOptions(ctx.Context, "content:product", ctx.ProjectID); oerr == nil {
			for _, c := range opts.Categories {
				view.Categories = append(view.Categories, FilterOption{Key: c.Name, Label: c.Name, Count: c.Count})
			}
			for _, b := range opts.Brands {
				view.Brands = append(view.Brands, FilterOption{Key: b.Name, Label: b.Name, Count: brandSeen[b.Name]})
			}
		}
	}
	// AGENTS.md 不变量 5：按确定性键序输出分类与品牌筛选选项，避免 map 遍历顺序引起非确定性构建产物。
	if len(view.Categories) == 0 && len(catSeen) > 0 {
		keys := make([]string, 0, len(catSeen))
		for k := range catSeen {
			keys = append(keys, k)
		}
		slices.Sort(keys)
		for _, k := range keys {
			view.Categories = append(view.Categories, FilterOption{Key: k, Label: k, Count: catSeen[k]})
		}
	}
	if len(view.Brands) == 0 && len(brandSeen) > 0 {
		keys := make([]string, 0, len(brandSeen))
		for k := range brandSeen {
			keys = append(keys, k)
		}
		slices.Sort(keys)
		for _, k := range keys {
			view.Brands = append(view.Brands, FilterOption{Key: k, Label: k, Count: brandSeen[k]})
		}
	}
	view.TotalCount = len(view.Items)
	return view, nil
}

func toItem(item map[string]any, currency string, siteLink func(string) string) ProductItem {
	str := func(k string) string {
		if v, ok := item[k]; ok && v != nil {
			return strings.TrimSpace(fmt.Sprint(v))
		}
		return ""
	}
	name := str("name")
	img := productkit.FirstImageURL(str("defaultImage"))
	if img == "" {
		img = productkit.FirstImageURL(str("images"))
	}
	pVal, _ := source.ItemFloat(item, source.ItemFieldMinPrice)
	price := str("priceRange")
	if price == "" && pVal > 0 {
		price = strconv.FormatFloat(pVal, 'f', 2, 64)
	}
	if price != "" && !strings.HasPrefix(price, currency) {
		price = currency + price
	}
	cmpPrice := str("comparePrice")
	if cmpPrice != "" && !strings.HasPrefix(cmpPrice, currency) {
		cmpPrice = currency + cmpPrice
	}
	href := "#"
	if slug := str("slug"); slug != "" {
		prefix := productkit.LocalizePrefix("", siteLink)
		href = strings.TrimRight(prefix, "/") + "/" + slug
	}
	return ProductItem{
		ID:           str("id"),
		Title:        name,
		Category:     str("categoryName"),
		Brand:        str("brandName"),
		PriceNum:     strconv.FormatFloat(pVal, 'f', 2, 64),
		Price:        price,
		ComparePrice: cmpPrice,
		OnSale:       cmpPrice != "",
		ImageURL:     img,
		Href:         href,
	}
}

func filterProvider(ctx *core.RenderContext) (core.CollectionFilterOptionsProvider, bool) {
	if ctx == nil {
		return nil, false
	}
	if productDS, ok := commerceport.ProductOf(ctx); ok && productDS != nil {
		if p, ok := productDS.(core.CollectionFilterOptionsProvider); ok {
			return p, true
		}
	}
	if ctx.Collection != nil {
		if p, ok := ctx.Collection.(core.CollectionFilterOptionsProvider); ok {
			return p, true
		}
	}
	return nil, false
}

func (v View) DeclareFeatures() (attrs, classes []string) {
	classes = []string{"mobile-filter-sticky", "mobile-filter-count", "mobile-filter-footer", "btn", "btn-primary", "btn-secondary", "btn-ghost", "btn-icon", "btn-sm", "form-select"}
	if len(v.Categories) > 0 || len(v.Brands) > 0 || v.ShowSaleOnly {
		classes = append(classes, "checkbox")
	}
	if v.ShowPriceFilter {
		classes = append(classes, "form-input")
	}
	return []string{"data-catalog-explorer"}, classes
}

func nodeViewOf(node *core.Node, topLevel bool, ctx *core.RenderContext) (*core.NodeView, error) {
	p, err := core.DecodeProps[Props](node.Props)
	if err != nil {
		return nil, fmt.Errorf("节点 %s: %w", node.ID, err)
	}
	classes := core.AdvancedClasses(node, &p, ctx, CompileCSS)
	view, err := BuildView(&p, ctx)
	if err != nil {
		return nil, fmt.Errorf("节点 %s: %w", node.ID, err)
	}
	core.DeclareViewFeatures(&view, ctx)
	return &core.NodeView{
		Type:     Type,
		Template: "catalog_explorer",
		NodeID:   node.ID,
		Classes:  strings.Join(classes, " "),
		TopLevel: topLevel,
		Props:    p,
		V:        view,
	}, nil
}
