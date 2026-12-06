// Package productkit 收纳商品数据解析与卡片格式化的纯函数。
//
// 这些能力原先散在已下线的 core.product / core.productCard 组件包里，
// 现在由商品图集、规格选择、加入购物车等原子组件与列表类组件共用；
// 这里只保留构建期可复用的解析与格式化逻辑，不注册任何组件。
package productkit

import (
	"math"
	"net/url"
	"strconv"
	"strings"

	"go_wp/pkg/builder/core"
	json "go_wp/pkg/jsonx"
)

// Image 是图集里的单张图：首图 Eager，其余懒加载。
type Image struct {
	URL string

	Alt string

	Eager bool
}

// ===== 规格维度与变体组合 =====
type OptionValue struct {
	Key string

	Label string
}

type OptionGroup struct {
	Key string

	Name string

	Values []OptionValue
}

// VariantChoice 是已启用 SKU 对应的一对稳定维度键和值键，展示文案不参与匹配。
type VariantChoice struct{ Group, Value string }

type VariantOption struct {
	ID      string
	Choices []VariantChoice

	SKUCode string

	Image string

	Price string

	ComparePrice string

	// RawPrice / RawComparePrice 是数据库原始数值（无币种前缀），供访客端按绑定面板的装饰重建显示串。
	RawPrice        string
	RawComparePrice string

	Labels string

	PriceCents int64

	PriceFactsURL string
	StockFactsURL string
}

type optionGroupJSON struct {
	Key    string `json:"key"`
	Name   string `json:"name"`
	Values []struct {
		Key   string `json:"key"`
		Label string `json:"label"`
	} `json:"values"`
}

type variantJSON struct {
	ID           string            `json:"id"`
	SKU          string            `json:"sku"`
	Price        string            `json:"price"`
	ComparePrice string            `json:"comparePrice"`
	Image        string            `json:"image"`
	Enabled      bool              `json:"enabled"`
	Options      map[string]string `json:"options"`
}

func ParseOptionGroups(raw string) []OptionGroup {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil
	}
	var rows []optionGroupJSON
	if err := json.Unmarshal([]byte(raw), &rows); err != nil {
		return nil
	}
	out := make([]OptionGroup, 0, len(rows))
	for _, r := range rows {
		if r.Key == "" {
			continue
		}
		values := make([]OptionValue, 0, len(r.Values))
		for _, v := range r.Values {
			if v.Key == "" {
				continue
			}
			values = append(values, OptionValue{Key: v.Key, Label: v.Label})
		}
		if len(values) == 0 {
			continue
		}
		out = append(out, OptionGroup{Key: r.Key, Name: r.Name, Values: values})
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

func ParseVariantOptions(raw string, groups []OptionGroup, currency, projectID, lang string) []VariantOption {
	raw = strings.TrimSpace(raw)

	if raw == "" {
		return nil
	}
	var rows []variantJSON
	if err := json.Unmarshal([]byte(raw), &rows); err != nil {
		return nil
	}
	labels := make(map[string]map[string]string, len(groups))
	for _, g := range groups {
		m := make(map[string]string, len(g.Values))
		for _, v := range g.Values {
			m[v.Key] = v.Label
		}
		labels[g.Key] = m
	}
	out := make([]VariantOption, 0, len(rows))
	for _, r := range rows {

		if !r.Enabled || strings.TrimSpace(r.ID) == "" || (len(groups) > 0 && len(r.Options) != len(groups)) {
			continue
		}
		parts := make([]string, 0, len(groups))
		choices := make([]VariantChoice, 0, len(groups))
		complete := true
		for _, g := range groups {
			key, ok := r.Options[g.Key]
			if !ok {
				complete = false
				break
			}
			label, ok := labels[g.Key][key]
			if !ok {
				complete = false
				break
			}
			name := g.Name
			if name == "" {
				name = g.Key
			}
			parts = append(parts, name+" "+label)
			choices = append(choices, VariantChoice{Group: g.Key, Value: key})
		}
		if !complete {
			continue
		}
		row := VariantOption{
			ID:      r.ID,
			Choices: choices,
			SKUCode: r.SKU, Image: strings.TrimSpace(r.Image), Labels: strings.Join(parts, " · "),
			Price: currency + r.Price, RawPrice: strings.TrimSpace(r.Price),
		}

		row.StockFactsURL = variantFactsURL(r.ID, projectID, lang)

		if cents, ok := priceYuanCents(r.Price); ok {
			row.PriceCents = cents
			row.PriceFactsURL = row.StockFactsURL
		}
		if strings.TrimSpace(r.ComparePrice) != "" {
			row.ComparePrice = currency + r.ComparePrice
			row.RawComparePrice = strings.TrimSpace(r.ComparePrice)
		}
		out = append(out, row)
	}
	return out
}

const PublicVariantsPath = "/api/site/product/variants"
const paramProjectID = "projectId"

func variantFactsURL(variantID, projectID, lang string) string {
	if strings.TrimSpace(variantID) == "" || strings.TrimSpace(projectID) == "" {
		return ""
	}
	q := url.Values{}
	q.Set(paramProjectID, strings.TrimSpace(projectID))
	q.Set("variantIds", variantID)
	if lang != "" {
		q.Set("lang", lang)
	}
	return PublicVariantsPath + "?" + q.Encode()
}

func priceYuanCents(text string) (int64, bool) {
	v, err := strconv.ParseFloat(strings.TrimSpace(text), 64)
	if err != nil || math.IsNaN(v) || math.IsInf(v, 0) || v < 0 {
		return 0, false
	}
	return int64(math.Round(v * 100)), true
}

// ===== 运行期标签（下架/改价/缺货等）=====
type LiveLabels struct{ Delisted, Updated, Unknown, Out, Low, In, Unavailable string }

func TranslateLiveLabels(text func(string, string) string) LiveLabels {
	if text == nil {
		text = func(_, fallback string) string { return fallback }
	}
	return LiveLabels{
		Delisted:    text("lpxdelisted", "该规格已下架，以结算为准"),
		Updated:     text("lpxupdated", "价格已更新为 %s，以结算为准"),
		Unknown:     text("stockcheckout", "以结算时库存为准"),
		Out:         text("stockout", "暂时缺货"),
		Low:         text("stocklow", "仅剩 %d 件"),
		In:          text("stockin", "库存充足"),
		Unavailable: text("ErrCartVarMiss", "规格不存在或已下架"),
	}
}

// ===== 卡片格式化 =====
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

func FormatPrice(currency, raw string) string {
	value := strings.TrimSpace(raw)
	if value == "" {
		return ""
	}
	amount, err := strconv.ParseFloat(value, 64)
	if err != nil || math.IsNaN(amount) || math.IsInf(amount, 0) {
		return currency + value
	}
	if currency == "" {
		return strconv.FormatFloat(amount, 'f', 2, 64)
	}
	return currency + " " + strconv.FormatFloat(amount, 'f', 2, 64)
}

func DiscountPercent(priceRaw, compareRaw string) int {
	price, perr := strconv.ParseFloat(strings.TrimSpace(priceRaw), 64)
	compare, cerr := strconv.ParseFloat(strings.TrimSpace(compareRaw), 64)
	if perr != nil || cerr != nil || price <= 0 || compare <= price {
		return 0
	}
	percent := int(math.Floor((compare - price) / compare * 100))
	if percent <= 0 {
		return 0
	}
	return percent
}
