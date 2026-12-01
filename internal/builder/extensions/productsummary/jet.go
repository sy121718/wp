package productsummary

import (
	"fmt"
	json "go_wp/pkg/jsonx"
	"html"
	"math"
	"regexp"
	"strconv"
	"strings"

	product "go_wp/internal/builder/extensions/product"
	"go_wp/pkg/builder/core"
)

type GuaranteeView struct {
	IconSVG string
	Label   string
}

type View struct {
	TitleTag string
	Title    string
	Subtitle string

	Category string
	Brand    string

	HasRating   bool
	Rating      string
	ReviewCount string

	Price        string
	ComparePrice string
	SavePercent  string

	SKU       string
	Excerpt   string
	ShowShare bool

	Guarantees []GuaranteeView
}

var tagStripRe = regexp.MustCompile(`<[^>]+>`)

func BuildView(p *Props, content core.ContentResolver) (View, error) {
	if p == nil {
		p = &Props{}
	}
	cur := effectiveCurrency(p)
	view := View{
		TitleTag:  effectiveTitleTag(p),
		ShowShare: p.ShowShare,
	}

	if effectiveMode(p) == ModeCurrent {
		if content == nil {
			return View{}, fmt.Errorf("%w: 请将商品摘要区放在商品详情模板中，或切换为静态示例模式", core.ErrIncompleteNode)
		}
		title, err := content.ResolveString("product.name")
		if err != nil {
			return View{}, fmt.Errorf("解析商品名称失败: %w", err)
		}
		view.Title = strings.TrimSpace(title)
		if sub, err := content.ResolveString("product.subtitle"); err == nil {
			view.Subtitle = strings.TrimSpace(sub)
		}
		if p.ShowCategory {
			if cat, err := content.ResolveString("product.categoryName"); err == nil {
				view.Category = strings.TrimSpace(cat)
			}
		}
		if p.ShowBrand {
			if br, err := content.ResolveString("product.brandName"); err == nil {
				view.Brand = strings.TrimSpace(br)
			}
		}
		if priceRaw, err := content.ResolveString("product.priceRange"); err == nil {
			view.Price = formatPrice(priceRaw, cur)
		}
		if cmpRaw, err := content.ResolveString("product.comparePrice"); err == nil {
			view.ComparePrice = formatPrice(cmpRaw, cur)
		}
		view.SavePercent = calcSavePercent(view.Price, view.ComparePrice, cur)

		if p.ShowSKU {
			if varRaw, err := content.ResolveString("product.variants"); err == nil {
				groups := product.ParseOptionGroups("")
				rows := product.ParseVariantOptions(strings.TrimSpace(varRaw), groups, cur, "", "")
				if len(rows) > 0 && rows[0].SKUCode != "" {
					view.SKU = rows[0].SKUCode
				}
			}
		}
		if p.ShowExcerpt {
			if desc, err := content.ResolveString("product.description"); err == nil {
				view.Excerpt = plainExcerpt(desc, 140)
			}
			if view.Excerpt == "" {
				view.Excerpt = view.Subtitle
			}
		}
		if p.ShowRating {
			view.Rating, view.ReviewCount = resolveRating(content)
			view.HasRating = view.Rating != ""
		}
	} else {
		view.Title = strings.TrimSpace(p.DemoTitle)
		view.Subtitle = strings.TrimSpace(p.DemoSubtitle)
		if p.ShowCategory {
			view.Category = strings.TrimSpace(p.DemoCategory)
		}
		if p.ShowBrand {
			view.Brand = strings.TrimSpace(p.DemoBrand)
		}
		view.Price = formatPrice(p.DemoPrice, cur)
		view.ComparePrice = formatPrice(p.DemoComparePrice, cur)
		view.SavePercent = calcSavePercent(view.Price, view.ComparePrice, cur)
		if p.ShowSKU {
			view.SKU = strings.TrimSpace(p.DemoSKU)
		}
		if p.ShowExcerpt {
			view.Excerpt = strings.TrimSpace(p.DemoExcerpt)
		}
		if p.ShowRating && strings.TrimSpace(p.DemoRating) != "" {
			view.HasRating = true
			view.Rating = strings.TrimSpace(p.DemoRating)
			view.ReviewCount = strings.TrimSpace(p.DemoReviewCount)
		}
	}

	if p.ShowGuarantees {
		for _, g := range p.Guarantees {
			label := strings.TrimSpace(g.Label)
			if label == "" {
				continue
			}
			svg, _ := core.IconSVG(strings.TrimSpace(g.Icon))
			view.Guarantees = append(view.Guarantees, GuaranteeView{
				IconSVG: svg,
				Label:   label,
			})
		}
	}
	return view, nil
}

func formatPrice(raw, currency string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return ""
	}
	if strings.HasPrefix(raw, currency) {
		return raw
	}
	return currency + raw
}

func calcSavePercent(price, compare, currency string) string {
	pStr := strings.TrimSpace(strings.TrimPrefix(price, currency))
	cStr := strings.TrimSpace(strings.TrimPrefix(compare, currency))
	pf, err1 := strconv.ParseFloat(pStr, 64)
	cf, err2 := strconv.ParseFloat(cStr, 64)
	if err1 != nil || err2 != nil || cf <= 0 || pf >= cf {
		return ""
	}
	pct := math.Round(((cf - pf) / cf) * 100)
	if pct <= 0 {
		return ""
	}
	return fmt.Sprintf("-%d%%", int(pct))
}

func plainExcerpt(raw string, maxRunes int) string {
	txt := html.UnescapeString(tagStripRe.ReplaceAllString(raw, " "))
	txt = strings.Join(strings.Fields(txt), " ")
	runes := []rune(txt)
	if len(runes) <= maxRunes {
		return txt
	}
	return string(runes[:maxRunes]) + "…"
}

func resolveRating(content core.ContentResolver) (string, string) {
	if content == nil {
		return "", ""
	}
	raw, err := content.ResolveString("product.rating")
	if err != nil || strings.TrimSpace(raw) == "" {
		return "", ""
	}
	raw = strings.TrimSpace(raw)
	if f, ferr := strconv.ParseFloat(raw, 64); ferr == nil && f > 0 {
		cnt := ""
		if cRaw, cerr := content.ResolveString("product.ratingCount"); cerr == nil {
			cnt = strings.TrimSpace(cRaw)
		}
		return fmt.Sprintf("%.1f", f), cnt
	}
	var payload struct {
		Average float64 `json:"average"`
		Count   int     `json:"count"`
	}
	if err := json.Unmarshal([]byte(raw), &payload); err == nil && payload.Average > 0 {
		return fmt.Sprintf("%.1f", payload.Average), strconv.Itoa(payload.Count)
	}
	return "", ""
}

func (v View) DeclareFeatures() (attrs, classes []string) {
	return []string{"data-product-summary"}, nil
}

func nodeViewOf(node *core.Node, topLevel bool, ctx *core.RenderContext) (*core.NodeView, error) {
	return core.ContentAtomViewOf(node, topLevel, ctx, Type, "product_summary", CompileCSS, BuildView)
}
