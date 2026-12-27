package productlist

import (
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"

	"go_wp/pkg/builder/core"
)

// CardField 描述自定义卡片里跟随目录条目变化的绑定，固定实体不参与访客筛选。
type CardField struct {
	NodeID  string
	Key     string
	Binding core.PropBinding
}

// renderCards 复用已分页、已排序的集合，卡片不再二次取数。
func (v *View) renderCards(node *core.Node, p *Props, ctx *core.RenderContext, items []map[string]any) error {
	custom := node != nil && len(node.Children) > 0
	if custom && ctx == nil {
		return fmt.Errorf("节点 %s: 卡片缺少编译上下文", node.ID)
	}
	if custom && len(items) == 0 && ctx.CanvasSlotFrames && (effectiveDataMode(p) == DataModeStatic || strings.TrimSpace(p.PickedIDs) == "") {
		v.Sample = true
		v.Empty = false
		for i := 1; i <= 3; i++ {
			n := strconv.Itoa(i)
			items = append(items, map[string]any{"name": ctx.Text("wbCardProduct", "商品示例") + " " + n, "url": "/sample-" + n, "priceRange": "199"})
		}
	}
	v.Cards = make([]CardView, 0, len(items))
	probe := assetProbe(ctx)
	for i, item := range items {
		card := cardViewOf(p, item, ctx.ResolveSiteLink, probe)
		if v.CatalogMode {
			card.Price, card.ComparePrice, card.DiscountPercent = "", "", ""
			card.HasPrice, card.HasComparePrice, card.HasDiscount = false, false, false
		}
		if custom {
			fields := maps.Clone(item)
			if fields == nil {
				fields = map[string]any{}
			}
			fields["name"], fields["defaultImage"], fields["imageAlt"] = card.Title, card.ImageURL, card.ImageAlt
			fields["url"] = card.Href
			fields["price"], fields["comparePrice"] = card.Price, card.ComparePrice
			if v.CatalogMode {
				for _, key := range []string{"priceRange", "minPrice", "maxPrice", "variants", "options", "product"} {
					delete(fields, key)
				}
			}
			nodes, err := ctx.BuildItem(node, node.Children, i, "product", fields)
			if err != nil {
				return err
			}
			card.Nodes = nodes
		}
		v.Cards = append(v.Cards, card)
	}
	if !custom || v.DataURL == "" {
		return nil
	}
	// 访客换页时从同一棵子树克隆。占位行不携带首件商品内容，首屏无商品时也有模板。
	fields := map[string]any{}
	var visit func([]*core.Node)
	visit = func(nodes []*core.Node) {
		for _, child := range nodes {
			if child == nil || child.Hidden {
				continue
			}
			for _, key := range slices.Sorted(maps.Keys(child.Bindings)) {
				b := child.Bindings[key]
				prefix, name, ok := strings.Cut(b.Field, ".")
				if !ok || b.EntityID != "" || (prefix != "product" && prefix != "item") {
					continue
				}
				v.CardFields = append(v.CardFields, CardField{NodeID: child.ID, Key: key, Binding: b})
				fields[name] = "/"
				if key == "src" {
					fields[name] = "https://card.invalid/cover"
				}
			}
			visit(child.Children)
		}
	}
	visit(node.Children)
	template, err := ctx.BuildItem(node, node.Children, len(items)+1, "product", fields)
	if err != nil {
		return err
	}
	v.CardTemplate = template
	return nil
}
