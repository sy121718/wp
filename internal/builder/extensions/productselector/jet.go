package productselector

import (
	"fmt"
	"go_wp/internal/builder/productbinding"
	"strings"

	"go_wp/internal/builder/productkit"
	"go_wp/pkg/builder/core"
)

type SwatchValue struct {
	Key         string
	Label       string
	SwatchColor string
	SwatchImage string
}

type SwatchGroup struct {
	Key    string
	Name   string
	Values []SwatchValue
}

type View struct {
	ProjectID   string
	HasOptions  bool
	SwatchStyle string

	OptionGroups []productkit.OptionGroup
	SwatchGroups []SwatchGroup

	VariantOptions []productkit.VariantOption

	ShowStock bool

	Currency      string
	StockFallback string
	LiveLabels    productkit.LiveLabels

	HasEmpty  bool
	EmptyText string
}

func BuildView(p *Props, content core.ContentResolver, projectID, lang string) (View, error) {
	if p == nil {
		return View{}, fmt.Errorf("规格选择器属性为空")
	}
	if content == nil {
		return View{}, fmt.Errorf("%w: 当前页面没有商品，请选择指定商品", core.ErrIncompleteNode)
	}
	optionsField, variantsField := EffectiveOptionsField(p), EffectiveVariantsField(p)
	optionsRaw, err := content.ResolveString(optionsField)
	if err != nil {
		return View{}, fmt.Errorf("解析商品字段 %q 失败: %w", optionsField, err)
	}
	variantsRaw, err := content.ResolveString(variantsField)
	if err != nil {
		return View{}, fmt.Errorf("解析商品字段 %q 失败: %w", variantsField, err)
	}

	groups := productkit.ParseOptionGroups(strings.TrimSpace(optionsRaw))
	rows := productkit.ParseVariantOptions(strings.TrimSpace(variantsRaw), groups, EffectiveCurrency(p), projectID, lang)
	if len(rows) == 0 {
		return View{}, fmt.Errorf("%w: 商品暂无可用规格，请选择有效商品", core.ErrIncompleteNode)
	}

	style := effectiveSwatchStyle(p)
	swatchGroups := buildSwatchGroups(groups, rows, style, parseColorMap(p.ColorMap))

	view := View{
		ProjectID:      strings.TrimSpace(projectID),
		SwatchStyle:    style,
		OptionGroups:   groups,
		SwatchGroups:   swatchGroups,
		VariantOptions: rows,
		HasOptions:     len(groups) > 0 && len(rows) > 1,
		ShowStock:      ShowStock(p),
		Currency:       EffectiveCurrency(p),
		StockFallback:  StockFallback,
		LiveLabels:     productkit.TranslateLiveLabels(nil),
	}
	if !view.HasOptions {
		view.EmptyText = EffectiveEmptyText(p)
		view.HasEmpty = view.EmptyText != ""
	}
	return view, nil
}

func buildSwatchGroups(groups []productkit.OptionGroup, rows []productkit.VariantOption, style string, colorMap map[string]string) []SwatchGroup {
	out := make([]SwatchGroup, 0, len(groups))
	for _, g := range groups {
		sg := SwatchGroup{Key: g.Key, Name: g.Name}
		for _, v := range g.Values {
			sv := SwatchValue{Key: v.Key, Label: v.Label}
			if style == SwatchColor {
				if c, ok := colorMap[g.Key+":"+v.Key]; ok {
					sv.SwatchColor = c
				} else if c, ok := colorMap[v.Key]; ok {
					sv.SwatchColor = c
				}
			} else if style == SwatchImage {
				sv.SwatchImage = firstVariantImageFor(rows, g.Key, v.Key)
			}
			sg.Values = append(sg.Values, sv)
		}
		out = append(out, sg)
	}
	return out
}

func firstVariantImageFor(rows []productkit.VariantOption, groupKey, valueKey string) string {
	for _, r := range rows {
		if r.Image == "" {
			continue
		}
		for _, ch := range r.Choices {
			if ch.Group == groupKey && ch.Value == valueKey {
				return r.Image
			}
		}
	}
	return ""
}

func (v View) DeclareFeatures() (attrs, classes []string) {
	if !v.HasOptions {
		return nil, nil
	}
	for _, vo := range v.VariantOptions {
		if (v.ShowStock && vo.StockFactsURL != "") || vo.PriceFactsURL != "" {
			return []string{"data-site-read", "data-site-product"}, nil
		}
	}
	return []string{"data-site-product"}, nil
}

func (v *View) ApplyI18n(text func(string, string) string) {
	v.LiveLabels = productkit.TranslateLiveLabels(text)
	v.StockFallback = v.LiveLabels.Unknown
}

func nodeViewOf(node *core.Node, topLevel bool, ctx *core.RenderContext) (*core.NodeView, error) {
	return core.ContentAtomViewOf(node, topLevel, ctx, Type, "product_selector", CompileCSS,
		func(p *Props, content core.ContentResolver) (View, error) {
			content, err := productbinding.Resolve(ctx, p.ProductSource, p.ProductID)
			if err != nil {
				return View{}, err
			}
			return BuildView(p, content, ctx.ProjectID, ctx.Lang)
		})
}
