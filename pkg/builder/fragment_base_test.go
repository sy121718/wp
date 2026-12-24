package builder

import (
	"strings"
	"testing"
)

func fragmentCSSFor(t *testing.T, html string) string {
	t.Helper()
	css, _, err := uiAssetsForScan(collectHTMLScan(html), "/* ui css */", nil, false)
	if err != nil {
		t.Fatalf("组装控件资源失败: %v", err)
	}
	return css
}

func TestCartBaseStyleInjectedByCartMarker(t *testing.T) {
	css := fragmentCSSFor(t, "<div data-site-cart>购物车</div>")
	if !strings.Contains(css, ".sky-cart-item {") {
		t.Fatalf("只声明 data-site-cart 的页面必须拿到购物车片段样式（页面上没有任何官方组件）；实际 CSS:\n%s", css)
	}
	if strings.Contains(css, ".sky-orders-item {") {
		t.Fatalf("页面没引用订单片段，不该带上订单片段样式（UIK-005 的按能力细分）；实际 CSS:\n%s", css)
	}

	if strings.Contains(css, "/* ui css */") {
		t.Fatalf("页面没有用任何控件类，控件基座样式不该被片段样式「顺带」注入；实际 CSS:\n%s", css)
	}
}

func TestFragmentBaseStyleNotInjectedWithoutFragmentReference(t *testing.T) {
	for _, html := range []string{
		"<div hx-get='/api/products?q=1'></div>",
		"<form hx-post='/_fragments/cart'></form>",
		"<div data-fragments='/_fragments/ordersList'></div>",
		"<script>var s = '/_fragments/ordersList';</script>",
	} {
		css := fragmentCSSFor(t, html)
		if strings.Contains(css, ".sky-cart-item {") {
			t.Errorf("输入 %s 不该注入片段样式；实际 CSS:\n%s", html, css)
		}
	}
}

func TestFragmentBaseStyleInRealProductDocument(t *testing.T) {
	doc, err := RenderDocument(&CompiledPage{
		HTML:     "<div data-site-cart></div>",
		UIStyle:  "/* ui css */",
		Features: nil,
	})
	if err != nil {
		t.Fatalf("RenderDocument: %v", err)
	}
	if !strings.Contains(doc, ".sky-cart-item {") {
		t.Fatalf("自定义入口的页面没拿到购物车片段样式；产物：\n%s", doc)
	}
}
