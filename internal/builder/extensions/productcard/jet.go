package productcard

import (
	"fmt"
	json "go_wp/pkg/jsonx"
	"strconv"
	"strings"

	"go_wp/pkg/builder/core"
)

func CompileCSS(id string, p *Props, b *core.CSSBuckets) {
	compileCSS(id, p, b)
}

type View struct {
	TitleTag string
	Currency string

	HasImage       bool
	ImageURL       string
	SecondImageURL string
	HasSecondImage bool

	ImageAlt string

	Brand    string
	HasBrand bool

	HasTitle bool
	Title    string

	Href string

	HasPrice bool
	Price    string

	HasComparePrice bool
	ComparePrice    string

	HasDiscount     bool
	DiscountPercent string

	ActionText string
	HasAction  bool

	Tags []string
}

func BuildView(p *Props, content core.ContentResolver, siteLink func(string) string) (view View, err error) {
	if p == nil {
		return View{}, fmt.Errorf("商品卡属性为空")
	}
	slots := p.slotFields()
	declared := 0
	for _, s := range slots {
		if s.Field != "" {
			declared++
		}
	}
	if declared == 0 {
		return View{}, fmt.Errorf("至少需要声明一个商品字段（主图 / 标题 / 价格 / 划线价 / 标签 / 链接）")
	}
	if content == nil {
		return View{}, fmt.Errorf("%w，无法解析商品字段", core.ErrContentResolverRequired)
	}

	view = View{TitleTag: effectiveTitleTag(p), Currency: effectiveCurrency(p)}
	var rawImageAlt, rawTitle, rawPrice, rawCompare string
	for _, s := range slots {
		if s.Field == "" {
			continue
		}
		value, rerr := content.ResolveString(s.Field)
		if rerr != nil {
			return View{}, fmt.Errorf("解析商品字段 %q 失败: %w", s.Field, rerr)
		}
		if strings.TrimSpace(value) == "" {
			continue
		}
		switch s.Slot {
		case slotImage:
			if url := FirstImageURL(value); url != "" {
				view.HasImage, view.ImageURL = true, url
			}
			if p.HoverSecondImage {
				if sec := SecondImageURL(value); sec != "" {
					view.HasSecondImage, view.SecondImageURL = true, sec
				}
			}
		case slotImageAlt:
			rawImageAlt = strings.TrimSpace(value)
		case slotTitle:
			view.HasTitle, view.Title = true, value
			rawTitle = strings.TrimSpace(value)
		case slotPrice:
			rawPrice = strings.TrimSpace(value)
			view.HasPrice, view.Price = true, view.Currency+rawPrice
		case slotComparePrice:
			rawCompare = strings.TrimSpace(value)
			view.HasComparePrice, view.ComparePrice = true, view.Currency+rawCompare
		case slotTags:
			view.Tags = ParseTagNames(value)
		case slotLink:

			view.Href = CardHref(LocalizePrefix(p.LinkPrefix, siteLink), value)
		}
	}

	if view.HasImage {
		view.ImageAlt = rawImageAlt
		if view.ImageAlt == "" {
			view.ImageAlt = rawTitle
		}
	}
	if p.ShowDiscountBadge {
		if pct := DiscountPercent(rawPrice, rawCompare); pct > 0 {
			view.HasDiscount, view.DiscountPercent = true, "-"+strconv.Itoa(pct)+"%"
		}
	}
	if act := strings.TrimSpace(p.ActionText); act != "" && view.Href != "" {
		view.HasAction, view.ActionText = true, act
	}
	return view, nil
}

func FirstImageURL(value string) string {
	trimmed := strings.TrimSpace(value)
	if strings.HasPrefix(trimmed, "[") {
		var urls []string
		if uerr := json.Unmarshal([]byte(trimmed), &urls); uerr != nil {
			return ""
		}
		for _, u := range urls {
			if s := strings.TrimSpace(u); s != "" {
				return s
			}
		}
		return ""
	}
	if strings.HasPrefix(trimmed, "{") {

		return ""
	}
	return trimmed
}

func SecondImageURL(value string) string {
	trimmed := strings.TrimSpace(value)
	if !strings.HasPrefix(trimmed, "[") {
		return ""
	}
	var urls []string
	if err := json.Unmarshal([]byte(trimmed), &urls); err != nil {
		return ""
	}
	seenFirst := false
	for _, u := range urls {
		s := strings.TrimSpace(u)
		if s == "" {
			continue
		}
		if !seenFirst {
			seenFirst = true
			continue
		}
		return s
	}
	return ""
}

func ParseTagNames(value string) []string {
	trimmed := strings.TrimSpace(value)
	if trimmed == "" {
		return nil
	}
	if strings.HasPrefix(trimmed, "[") {
		var names []string
		if uerr := json.Unmarshal([]byte(trimmed), &names); uerr != nil {
			return nil
		}
		out := make([]string, 0, len(names))
		for _, n := range names {
			if s := strings.TrimSpace(n); s != "" {
				out = append(out, s)
			}
		}
		return out
	}
	return []string{trimmed}
}

func CardHref(prefix, value string) string {
	v := strings.TrimSpace(value)
	if v == "" {
		return ""
	}
	if !strings.HasPrefix(v, "/") && !strings.HasPrefix(v, "#") && !hasScheme(v) {
		p := strings.TrimSpace(prefix)
		if p == "" {

			if !core.IsSafeURL("/" + v) {
				return ""
			}
			return v
		}
		out := strings.TrimSuffix(p, "/") + "/" + strings.TrimPrefix(v, "/")
		if !core.IsSafeURL(out) {
			return ""
		}
		return out
	}
	if !core.IsSafeURL(v) {
		return ""
	}
	return v
}

func LocalizePrefix(prefix string, siteLink func(string) string) string {
	if strings.TrimSpace(prefix) == "" {
		return prefix
	}
	return core.SiteLinkOrSame(siteLink, prefix)
}

func hasScheme(s string) bool {
	idx := strings.Index(s, ":")
	if idx <= 0 {
		return false
	}
	for i := 0; i < idx; i++ {
		c := s[i]
		ok := (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') ||
			(c >= '0' && c <= '9') || c == '+' || c == '-' || c == '.'
		if !ok {
			return false
		}
	}
	return true
}

// buildStaticView 把静态录入的一条商品直接映射成卡片，不读取内容解析器。
func buildStaticView(p *Props, siteLink func(string) string) View {
	entry := p.StaticItem
	view := View{TitleTag: effectiveTitleTag(p), Currency: effectiveCurrency(p)}
	if url := FirstImageURL(entry.Image); url != "" {
		view.HasImage, view.ImageURL = true, url
	}
	if p.HoverSecondImage {
		if sec := FirstImageURL(entry.HoverImage); sec != "" {
			view.HasSecondImage, view.SecondImageURL = true, sec
		}
	}
	view.ImageAlt = strings.TrimSpace(entry.ImageAlt)
	if view.ImageAlt == "" {
		view.ImageAlt = strings.TrimSpace(entry.Title)
	}
	if brand := strings.TrimSpace(entry.Brand); brand != "" {
		view.HasBrand, view.Brand = true, brand
	}
	if title := strings.TrimSpace(entry.Title); title != "" {
		view.HasTitle, view.Title = true, title
	}
	price := strings.TrimSpace(entry.Price)
	if price != "" {
		view.HasPrice, view.Price = true, view.Currency+price
	}
	compare := strings.TrimSpace(entry.ComparePrice)
	if compare != "" {
		view.HasComparePrice, view.ComparePrice = true, view.Currency+compare
	}
	if p.ShowDiscountBadge {
		if pct := DiscountPercent(price, compare); pct > 0 {
			view.HasDiscount, view.DiscountPercent = true, "-"+strconv.Itoa(pct)+"%"
		}
	}
	view.Tags = ParseTagNames(entry.Tags)
	view.Href = CardHref(LocalizePrefix(p.LinkPrefix, siteLink), entry.Link)
	if act := strings.TrimSpace(p.ActionText); act != "" && view.Href != "" {
		view.HasAction, view.ActionText = true, act
	}
	return view
}

func nodeViewOf(node *core.Node, topLevel bool, ctx *core.RenderContext) (*core.NodeView, error) {
	var p Props
	if len(node.Props) > 0 {
		if err := json.Unmarshal(node.Props, &p); err != nil {
			return nil, fmt.Errorf("节点 %s props 反序列化失败: %w", node.ID, err)
		}
	}
	if effectiveDataMode(&p) == DataModeStatic {
		view := buildStaticView(&p, ctx.ResolveSiteLink)
		classes := core.AdvancedClasses(node, &p, ctx, CompileCSS)
		core.ApplyI18n(&view, ctx)
		core.DeclareViewFeatures(&view, ctx)
		return &core.NodeView{Type: Type, Template: "product_card", NodeID: node.ID,
			Classes: strings.Join(classes, " "), TopLevel: topLevel, Props: p, V: view}, nil
	}
	return core.ContentAtomViewOf(node, topLevel, ctx, Type, "product_card", CompileCSS, func(p *Props, content core.ContentResolver) (View, error) {
		return BuildView(p, content, ctx.ResolveSiteLink)
	})
}
