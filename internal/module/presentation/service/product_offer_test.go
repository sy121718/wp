package presentationservice

import (
	"errors"
	"strings"
	"testing"

	"go_wp/pkg/builder"
)

func TestProductOfferUsesPriceWithoutGuessingInventory(t *testing.T) {
	for _, tc := range []struct{ name, variants, sku string }{
		{"无规格字段", "", ""},
		{"空规格", "[]", ""},
		{"禁用规格", `[{"sku":"A","price":"19.90","enabled":false}]`, ""},
		{"报价来自第二个规格", `[{"sku":"A","price":"29","enabled":true},{"sku":"B","price":"19.9","enabled":true}]`, "B"},
		{"禁用同价规格", `[{"sku":"A","price":"19.9","enabled":false},{"sku":"B","price":"19.90","enabled":true}]`, "B"},
		{"同价不唯一", `[{"sku":"A","price":"19.9","enabled":true},{"sku":"B","price":"19.9","enabled":true}]`, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			page := &builder.Page{}
			page.Settings.SEO.ProductOffer = &builder.ProductOfferLD{Price: "99", Availability: "InStock"}
			src := stubEntitySrc{values: map[string]string{"product.sku": "A", "product.price": "19.90", "product.variants": tc.variants, "product.ratingCount": "12", "product.rating": "4.5"}}
			if err := applyEntitySEO(page, "product", "/item", []string{"sku", "price", "variants", "ratingCount", "rating"}, src); err != nil {
				t.Fatal(err)
			}
			offer := page.Settings.SEO.ProductOffer
			if offer == nil || offer.Price != "19.90" || offer.SKU != tc.sku || offer.Availability != "" || offer.RatingCount != 12 || offer.RatingValue != 4.5 {
				t.Fatalf("商品报价与已知事实不符: %+v", offer)
			}
		})
	}
}

type failedPriceResolver struct{ err error }

func (r failedPriceResolver) ResolveString(string) (string, error) { return "", r.err }

func TestProductOfferNeverReusesTemplateFacts(t *testing.T) {
	page := &builder.Page{}
	page.Settings.SEO.ProductOffer = &builder.ProductOfferLD{Price: "99", Availability: "InStock"}
	if err := applyEntitySEO(page, "product", "/item", []string{"price"}, stubEntitySrc{}); err != nil || page.Settings.SEO.ProductOffer != nil {
		t.Fatalf("缺价格时沿用了模板的旧报价: %+v %v", page.Settings.SEO.ProductOffer, err)
	}
	readErr := errors.New("读取失败")
	err := applyEntitySEO(page, "product", "/item", []string{"price"}, failedPriceResolver{readErr})
	if !errors.Is(err, readErr) || !strings.Contains(err.Error(), "product.price") {
		t.Fatalf("未保留报价字段和读取错误: %v", err)
	}
}
