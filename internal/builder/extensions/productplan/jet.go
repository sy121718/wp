package productplan

import (
	"fmt"
	"strings"

	"go_wp/internal/builder/commerceport"
	"go_wp/pkg/builder/core"
	"go_wp/pkg/builder/source"
	json "go_wp/pkg/jsonx"
)

type option struct {
	Key    string `json:"key"`
	Name   string `json:"name"`
	Values []struct {
		Key   string `json:"key"`
		Label string `json:"label"`
	} `json:"values"`
}
type variant struct {
	ID      string            `json:"id"`
	Price   string            `json:"price,omitempty"`
	Options map[string]string `json:"options"`
	Enabled bool              `json:"enabled"`
}
type product struct {
	Slug     string    `json:"slug"`
	Name     string    `json:"name"`
	Subtitle string    `json:"subtitle"`
	URL      string    `json:"url"`
	Image    string    `json:"image"`
	Groups   []option  `json:"groups"`
	Variants []variant `json:"variants"`
}
type View struct {
	Hub          bool
	Items, Scope string
}

func (View) DeclareFeatures() ([]string, []string) {
	return []string{"data-productplan"}, []string{"btn"}
}

// 清单只携带当前站点公开的展示字段，库存与结算继续由原入口核验。
func BuildView(p *Props, ctx *core.RenderContext) (View, error) {
	v := View{Hub: p.Mode == "" || p.Mode == "list"}
	if !v.Hub {
		picks, err := json.Marshal(p.Items)
		v.Items = string(picks)
		return v, err
	}
	site, _ := commerceport.CatalogSite(ctx.Context)
	v.Scope = ctx.ProjectID + "/" + site
	resolver := ctx.Collection
	if ds, ok := commerceport.ProductOf(ctx); ok && ds != nil {
		resolver = ds
	}
	if resolver == nil {
		return v, nil
	}
	limit := p.Limit
	if limit == 0 {
		limit = 16
	}
	filter := map[string]string{"status": "published"}
	var rows []map[string]any
	var err error
	if pager, ok := resolver.(core.CollectionPager); ok {
		page, e := pager.ResolveCollectionPage(ctx.Context, commerceport.CollectionSourceProduct, core.CollectionQuery{Filter: filter, Limit: limit})
		rows, err = page.Items, e
	} else {
		rows, err = resolver.ResolveCollection(ctx.Context, commerceport.CollectionSourceProduct, filter)
	}
	if err != nil {
		return v, fmt.Errorf("读取搭配商品: %w", err)
	}
	products := make([]product, 0, min(len(rows), limit))
	catalog := commerceport.CommerceOf(ctx).CatalogMode
	for _, r := range rows[:min(len(rows), limit)] {
		get := func(k string) string { return source.ItemString(r, k) }
		x := product{Slug: get("slug"), Name: get("name"), Subtitle: get("subtitle"), Image: get("defaultImage"), URL: ctx.ResolveSiteLink(get("url"))}
		if x.Slug == "" || x.URL == "" || !core.IsSafeURL(x.URL) {
			continue
		}
		if !core.IsSafeMediaURL(x.Image) {
			x.Image = ""
		}
		if raw := get("options"); raw != "" {
			if err = json.Unmarshal([]byte(raw), &x.Groups); err != nil {
				return v, fmt.Errorf("解析商品选项: %w", err)
			}
		}
		var variants []variant
		if raw := get("variants"); raw != "" {
			if err = json.Unmarshal([]byte(raw), &variants); err != nil {
				return v, fmt.Errorf("解析商品规格: %w", err)
			}
		}
		for _, item := range variants {
			if !item.Enabled || item.ID == "" {
				continue
			}
			if catalog {
				item.Price = ""
			}
			x.Variants = append(x.Variants, item)
		}
		if len(x.Variants) > 0 {
			products = append(products, x)
		}
	}
	encoded, err := json.MarshalSign(products)
	v.Items = string(encoded)
	return v, err
}
func nodeViewOf(node *core.Node, top bool, ctx *core.RenderContext) (*core.NodeView, error) {
	p, err := core.DecodeProps[Props](node.Props)
	if err != nil {
		return nil, err
	}
	v, err := BuildView(&p, ctx)
	if err != nil {
		return nil, fmt.Errorf("节点 %s: %w", node.ID, err)
	}
	classes := core.AdvancedClasses(node, &p, ctx, CompileCSS)
	core.DeclareViewFeatures(&v, ctx)
	return &core.NodeView{Type: Type, Template: "productplan", NodeID: node.ID, Classes: strings.Join(classes, " "), TopLevel: top, Props: p, V: v}, nil
}
