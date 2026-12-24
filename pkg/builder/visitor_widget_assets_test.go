package builder

import (
	commerceport "go_wp/internal/builder/commerceport"
	"slices"
	"strings"
	"testing"

	"go_wp/pkg/builder/core"
)

// 用发布组件的真实标记与嵌入源码核对裁剪结果，不靠接口 URL 或脚本内的示例字样识别组件。
func TestPublishedVisitorWidgetAssets(t *testing.T) {
	set, sources := crosscheckSet(t), realUISources(t)
	account := probeNode("account", "core.userForms", `{"mode":"login"}`)
	add := probeNode("add", "core.addToCart", `{}`)
	cart := probeNode("cart", "core.cartIcon", `{}`)
	summary := probeNode("summary", "core.cartIcon", `{"mode":"summary"}`)
	checkout := probeNode("checkout", "core.checkoutForm", `{}`)
	orders := probeNode("orders", "core.orderList", `{}`)
	text := probeNode("text", "core.heading", `{"text":"data-site-cart /api/site/cart data-site-orders /api/site/orders data-user-form"}`)
	countdown := probeNode("countdown", "core.countdown", `{"targetDate":"2030-01-01T00:00:00Z"}`)

	const accountJS, cartJS, ordersJS = "site-user.js", "site-commerce.js", "site-orders.js"
	for _, tc := range []struct {
		name    string
		nodes   []*core.Node
		widgets []string
	}{
		{"账号", []*core.Node{account}, []string{accountJS}},
		{"加购", []*core.Node{add}, []string{cartJS}},
		{"购物车", []*core.Node{cart}, []string{cartJS}},
		{"只读摘要", []*core.Node{summary}, []string{cartJS}},
		{"结算", []*core.Node{checkout}, []string{cartJS}},
		{"订单", []*core.Node{orders}, []string{ordersJS}},
		{"混合", []*core.Node{orders, checkout, cart, add, account}, []string{accountJS, cartJS, ordersJS}},
		{"纯展示", []*core.Node{text}, nil},
		{"仅本地增强", []*core.Node{countdown}, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			page := crosscheckCompile(t, set, tc.nodes, WithCompileMode(CompileModePublish), WithUISources(sources),
				WithProjectID("project-1"), WithRenderAttachment(commerceport.CheckoutOption(checkoutCountries())),
				WithArchiveEntity("product", "current-product"), WithContentResolver(variantFixtureResolver{}))
			doc := renderOrFatal(t, page)
			t.Logf("真实发布产物 %s 原始=%d gzip=%d", tc.name, len(doc), gzipLen(doc))
			if tc.nodes[0] == countdown && !strings.Contains(doc, "function initCountdowns") {
				t.Fatal("本地倒计时仍须携带自己的增强")
			}
			attrs := collectHTMLFeatures(page.HTML)
			for marker, file := range map[string]string{"data-user-form": accountJS, "data-site-cart": cartJS, "data-site-orders": ordersJS} {
				if _, present := attrs[marker]; present != slices.Contains(tc.widgets, file) {
					t.Errorf("产物中的 %s 与预期组件不符：存在=%t", marker, present)
				}
			}

			var want []string
			if tc.nodes[0] == summary {
				want = []string{"site-data.js", cartJS}
			} else if len(tc.widgets) != 0 {
				want = slices.Concat([]string{"site-data.js", "request.js", "native-form.js"}, tc.widgets)
				if _, ok := attrs["data-requires-js"]; ok {
					want = append(want, "requires_js.js")
				}
			}
			previous := -1
			for _, file := range want {
				src := sources[file]
				position := strings.Index(doc, src)
				if src == "" || position <= previous || strings.Count(doc, src) != 1 {
					t.Fatalf("依赖 %s 未按序且唯一地进入产物", file)
				}
				previous = position
			}
			for file, src := range sources {
				if !slices.Contains(want, file) && strings.Contains(doc, src) {
					t.Errorf("产物加载了无关脚本 %s", file)
				}
			}
			if _, jsonWrite := attrs["data-write-builder"]; jsonWrite {
				t.Error("访客普通写表单不能启用 JSON 请求对象提供器")
			}
		})
	}
}
