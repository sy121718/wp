package productsummary

import (
	"errors"
	"strings"
	"testing"

	"go_wp/pkg/builder/core"
)

type stubContent map[string]string

func (s stubContent) ResolveString(field string) (string, error) {
	if v, ok := s[field]; ok {
		return v, nil
	}
	return "", errors.New("missing")
}

func TestBuildViewStaticAndDiscount(t *testing.T) {
	v, err := BuildView(&Props{
		DataMode:         ModeStatic,
		TitleTag:         "h1",
		Currency:         "¥",
		ShowCategory:     true,
		ShowBrand:        true,
		ShowSKU:          true,
		ShowGuarantees:   true,
		DemoCategory:     "耳机",
		DemoBrand:        "SONIC",
		DemoTitle:        "Pro 耳机",
		DemoPrice:        "75.00",
		DemoComparePrice: "100.00",
		DemoSKU:          "SKU-75",
		Guarantees:       []GuaranteeItem{{Icon: "check", Label: "正品直供"}},
	}, nil)
	if err != nil {
		t.Fatalf("BuildView(static): %v", err)
	}
	if v.Price != "¥75.00" || v.SavePercent != "-25%" || v.SKU != "SKU-75" || len(v.Guarantees) != 1 {
		t.Fatalf("摘要视图字段计算异常: %+v", v)
	}
}

func TestBuildViewCurrentProduct(t *testing.T) {
	if _, err := BuildView(&Props{DataMode: ModeCurrent}, nil); !errors.Is(err, core.ErrIncompleteNode) {
		t.Fatalf("当前商品缺少上下文应报错，实际 %v", err)
	}
	v, err := BuildView(&Props{
		DataMode:     ModeCurrent,
		ShowBrand:    true,
		ShowCategory: true,
		ShowSKU:      true,
		ShowExcerpt:  true,
		ShowRating:   true,
	}, stubContent{
		"product.name":         "实时音响",
		"product.brandName":    "ACME",
		"product.categoryName": "HiFi",
		"product.priceRange":   "1999",
		"product.comparePrice": "2499",
		"product.description":  "<p>旗舰声学<strong>调校</strong>与低音单元</p>",
		"product.rating":       "4.85",
		"product.ratingCount":  "64",
		"product.variants":     `[{"id":"v1","sku":"ACME-01","price":"1999","enabled":true,"options":{}}]`,
	})
	if err != nil {
		t.Fatalf("BuildView(current): %v", err)
	}
	if v.Title != "实时音响" || v.Brand != "ACME" || v.SKU != "ACME-01" || !v.HasRating || v.Rating != "4.8" || v.ReviewCount != "64" || !strings.Contains(v.Excerpt, "旗舰声学 调校") {
		t.Fatalf("当前商品绑定字段异常: %+v", v)
	}
}
