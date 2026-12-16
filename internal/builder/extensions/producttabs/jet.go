package producttabs

import (
	"cmp"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"go_wp/internal/builder/commerceport"
	"go_wp/internal/builder/productkit"
	"go_wp/pkg/builder/core"
	"go_wp/pkg/builder/source"
)

type ProductCardItem struct {
	Title        string
	Price        string
	ComparePrice string
	ImageURL     string
	Href         string
}

type TabPanel struct {
	ID    string
	Title string
	Items []ProductCardItem
}

type View struct {
	Heading string
	Empty   bool
	Tabs    []TabPanel
}

func BuildView(p *Props, ctx *core.RenderContext) (View, error) {
	if p == nil {
		p = &Props{}
	}
	view := View{Heading: strings.TrimSpace(p.Heading)}
	cur := effectiveCurrency(p)
	defaultLimit := effectivePerTab(p)

	tabDefs := p.Tabs
	if len(tabDefs) == 0 {
		tabDefs = []TabGroup{{Title: "精选推荐", Order: "newest", Limit: defaultLimit}}
	}

	if effectiveMode(p) == ModeStatic {
		demoCatalog := []ProductCardItem{
			{Title: "监听头戴耳机 Pro", Price: cur + "1299.00", ComparePrice: cur + "1599.00", ImageURL: "/static/img/placeholder-card.svg", Href: "#"},
			{Title: "声学桌面音箱 S2", Price: cur + "899.00", ImageURL: "/static/img/compare-before.svg", Href: "#"},
			{Title: "便携解码耳放 Mini", Price: cur + "459.00", ComparePrice: cur + "529.00", ImageURL: "/static/img/compare-after.svg", Href: "#"},
			{Title: "无氧铜平衡线材", Price: cur + "199.00", ImageURL: "/static/img/placeholder-card.svg", Href: "#"},
		}
		for i, td := range tabDefs {
			title := strings.TrimSpace(td.Title)
			if title == "" {
				title = fmt.Sprintf("分组 %d", i+1)
			}
			lim := td.Limit
			if lim <= 0 {
				lim = defaultLimit
			}
			items := make([]ProductCardItem, 0, lim)
			for j := 0; j < lim && j < len(demoCatalog); j++ {
				items = append(items, demoCatalog[(i+j)%len(demoCatalog)])
			}
			view.Tabs = append(view.Tabs, TabPanel{
				ID:    fmt.Sprintf("ptab-%d", i+1),
				Title: title,
				Items: items,
			})
		}
		return view, nil
	}

	if ctx == nil {
		return View{}, nil
	}
	productDS, _ := commerceport.ProductOf(ctx)
	if productDS == nil && ctx.Collection == nil {
		return View{}, fmt.Errorf("%w: 多页签商品陈列缺少商品数据源，请切换为静态示例或在站点工程中预览", core.ErrIncompleteNode)
	}
	resolver := ctx.Collection
	if productDS != nil {
		resolver = productDS
	}

	for i, td := range tabDefs {
		title := strings.TrimSpace(td.Title)
		if title == "" {
			continue
		}
		filter := map[string]string{}
		if cid := strings.TrimSpace(td.CategoryID); cid != "" {
			filter["categoryId"] = cid
		}
		rows, err := resolver.ResolveCollection(ctx.Context, "content:product", filter)
		if err != nil {
			return View{}, fmt.Errorf("解析页签 %q 商品集合失败: %w", title, err)
		}
		sortTabRows(rows, td.Order)
		lim := td.Limit
		if lim <= 0 {
			lim = defaultLimit
		}
		if len(rows) > lim {
			rows = rows[:lim]
		}
		cards := make([]ProductCardItem, 0, len(rows))
		for _, r := range rows {
			cards = append(cards, toCardItem(r, cur, ctx.ResolveSiteLink))
		}
		view.Tabs = append(view.Tabs, TabPanel{
			ID:    fmt.Sprintf("ptab-%d", i+1),
			Title: title,
			Items: cards,
		})
	}
	if len(view.Tabs) == 0 {
		view.Empty = true
	}
	return view, nil
}

func sortTabRows(items []map[string]any, order string) {
	if order == "price_asc" || order == "price_desc" {
		slices.SortStableFunc(items, func(a, b map[string]any) int {
			pa, _ := source.ItemFloat(a, source.ItemFieldMinPrice)
			pb, _ := source.ItemFloat(b, source.ItemFieldMinPrice)
			if order == "price_asc" {
				return cmp.Compare(pa, pb)
			}
			return cmp.Compare(pb, pa)
		})
		return
	}
	slices.SortStableFunc(items, func(a, b map[string]any) int {
		ta, _ := source.ItemTime(a, source.ItemFieldCreatedAt)
		tb, _ := source.ItemTime(b, source.ItemFieldCreatedAt)
		return tb.Compare(ta)
	})
}

func toCardItem(item map[string]any, currency string, siteLink func(string) string) ProductCardItem {
	str := func(k string) string {
		if v, ok := item[k]; ok && v != nil {
			return strings.TrimSpace(fmt.Sprint(v))
		}
		return ""
	}
	title := str("name")
	if title == "" {
		title = str("title")
	}
	img := productkit.FirstImageURL(str("defaultImage"))
	if img == "" {
		img = productkit.FirstImageURL(str("images"))
	}
	price := str("priceRange")
	if price == "" {
		if p, ok := source.ItemFloat(item, source.ItemFieldMinPrice); ok && p > 0 {
			price = strconv.FormatFloat(p, 'f', 2, 64)
		}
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
	return ProductCardItem{
		Title:        title,
		Price:        price,
		ComparePrice: cmpPrice,
		ImageURL:     img,
		Href:         href,
	}
}

func (v View) DeclareFeatures() (attrs, classes []string) {
	if v.Empty {
		return nil, nil
	}
	return []string{"data-product-tabs-showcase"}, nil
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
		Template: "product_tabs",
		NodeID:   node.ID,
		Classes:  strings.Join(classes, " "),
		TopLevel: topLevel,
		Props:    p,
		V:        view,
	}, nil
}
