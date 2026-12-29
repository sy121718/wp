package builder

import (
	"strings"
	"testing"
)

func TestBuildSEOHeadProductJSONLD(t *testing.T) {
	head := BuildSEOHead(SEO{
		SchemaType: "product",
		ProductOffer: &ProductOfferLD{
			SKU:           "SZ_TEE_001",
			Price:         "99",
			PriceCurrency: "CNY",
			Availability:  "InStock",
			RatingValue:   4.5,
			RatingCount:   12,
		},
	}, "/products/summer-shirt", "夏季衬衫", "纯棉透气", "首页", nil)

	for _, want := range []string{
		"<script type=\"application/ld+json\">",
		"\"@type\":\"Product\"",
		"\"sku\":\"SZ_TEE_001\"",
		"\"offers\":",
		"\"@type\":\"Offer\"",
		"\"price\":\"99\"",
		"\"priceCurrency\":\"CNY\"",
		"\"availability\":\"https://schema.org/InStock\"",
		"\"url\":\"/products/summer-shirt\"",
		"\"aggregateRating\":",
		"\"ratingValue\":4.5",
		"\"reviewCount\":12",
	} {
		if !strings.Contains(head, want) {
			t.Fatalf("SEO 头缺少 %q\n实际: %s", want, head)
		}
	}
}

func TestBuildSEOHeadWithSiteAutoCanonicalAndLocale(t *testing.T) {
	head := BuildSEOHeadWithSite(SEO{
		Title:       "ATK Mice",
		Description: "Ultralight wireless mice",
		SchemaType:  "itemlist",
		OGImage:     "https://cdn.example.com/og.jpg",
	}, "/collections/mice", "", "", "Home", nil, "ATK Gaming Gear", "en-US")

	for _, want := range []string{
		`<link rel="canonical" href="/collections/mice">`,
		`<meta property="og:url" content="/collections/mice">`,
		`<meta property="og:site_name" content="ATK Gaming Gear">`,
		`<meta property="og:locale" content="en_US">`,
		`<meta property="og:image" content="https://cdn.example.com/og.jpg">`,
		`<meta name="twitter:card" content="summary_large_image">`,
		`"@type":"ItemList"`,
	} {
		if !strings.Contains(head, want) {
			t.Fatalf("SEO 头缺少 %q\n实际: %s", want, head)
		}
	}
}

func TestProductOfferAvailabilityRequiresExplicitValue(t *testing.T) {
	for _, status := range []string{"", "  ", "InStock", "OutOfStock"} {
		head := BuildSEOHead(SEO{SchemaType: "product", ProductOffer: &ProductOfferLD{Price: "0", Availability: status}}, "/item", "商品", "", "", nil)
		offers, ok := headJSONLD(t, head)["offers"].(map[string]any)
		if !ok || offers["price"] != "0" {
			t.Fatalf("有效零价丢失: %s", head)
		}
		got, present := offers["availability"]
		if strings.TrimSpace(status) == "" {
			if present {
				t.Fatalf("无库存事实时生成了 %v", got)
			}
		} else if got != "https://schema.org/"+status {
			t.Fatalf("库存状态被改写: %v", got)
		}
	}
}
