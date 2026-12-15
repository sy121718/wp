package builder

import (
	"strings"
	"testing"
)

func TestBuildSEOHeadWithOptionsUsesProjectBaseAndCompliantJSONLD(t *testing.T) {
	t.Setenv(siteBaseURLEnv, "")

	head := BuildSEOHeadWithOptions(SEO{
		Title:        "商品名",
		SchemaType:   "product",
		OGImage:      "/storage/a.jpg",
		ProductOffer: &ProductOfferLD{Price: "19.90", PriceCurrency: "CNY"},
	}, "/p/1", "", "", "首页", []Alternate{
		{Lang: "zh-CN", Href: "/zh/p/1", Default: true},
		{Lang: "en-US", Href: "/en/p/1"},
	}, SEOHeadOptions{
		SiteName: "示例站点", Lang: "zh-CN", BaseURL: "https://shop.example.com", HasBreadcrumb: true,
	})

	for _, want := range []string{
		`<link rel="canonical" href="https://shop.example.com/p/1">`,
		`<meta property="og:image" content="https://shop.example.com/storage/a.jpg">`,
		`<link rel="alternate" hreflang="zh-CN" href="https://shop.example.com/zh/p/1">`,
		`<link rel="alternate" hreflang="en-US" href="https://shop.example.com/en/p/1">`,
		`"@type":"Product"`,
	} {
		if !strings.Contains(head, want) {
			t.Errorf("SEO head 缺少 %q：\n%s", want, head)
		}
	}
	if strings.Contains(head, `"headline"`) {
		t.Errorf("Product 结构化数据不应写 headline：\n%s", head)
	}
	if strings.Contains(head, `"breadcrumb"`) {
		t.Errorf("页面已有 breadcrumb 组件时不应重复输出 JSON-LD 面包屑：\n%s", head)
	}
}

func TestBuildSEOHeadWithOptionsOrganizationUsesSiteName(t *testing.T) {
	t.Setenv(siteBaseURLEnv, "")
	head := BuildSEOHeadWithOptions(SEO{Title: "页面标题"}, "/", "", "", "首页", nil, SEOHeadOptions{
		SiteName: "工程站点名", BaseURL: "https://shop.example.com",
	})
	if !strings.Contains(head, `"name":"工程站点名"`) {
		t.Errorf("Organization 应使用工程站点名：\n%s", head)
	}
	if strings.Contains(head, `"name":"页面标题"`) && !strings.Contains(head, `"name":"工程站点名"`) {
		t.Errorf("Organization 不应使用页面 title：\n%s", head)
	}
}

func TestPageLayoutMainLandmarkDefaultsOn(t *testing.T) {
	page, err := ParsePage([]byte(`{"settings":{"layout":{"mode":"full"}},"root":[{"id":"h1","type":"core.heading","props":{"text":"标题"}}]}`))
	if err != nil {
		t.Fatalf("ParsePage: %v", err)
	}
	if !page.Settings.Layout.MainLandmark {
		t.Fatal("未显式配置 mainLandmark 应默认开启")
	}
	off, err := ParsePage([]byte(`{"settings":{"layout":{"mode":"full","mainLandmark":false}},"root":[]}`))
	if err != nil {
		t.Fatalf("ParsePage off: %v", err)
	}
	if off.Settings.Layout.MainLandmark {
		t.Fatal("显式 mainLandmark=false 应保持关闭")
	}
}
