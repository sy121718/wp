package builder

import (
	"slices"
	"strings"
	"testing"

	"go_wp/internal/builder/commerceport"
	projectcontract "go_wp/internal/module/project/contract"
	"go_wp/internal/templates"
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
			has := func(key string) bool { _, ok := attrs[key]; return ok }
			scanning := has("data-read-target") || slices.Contains(tc.widgets, cartJS) || has("data-user-form")
			if scanning {
				want = append(want, "_util.js")
			}
			if len(tc.widgets) > 0 {
				want = append(want, "site-data.js")
			}
			if has("data-write") || has("data-write-host") || has("data-read-target") {
				want = append(want, "request.js")
			}
			if has("data-read-target") {
				want = append(want, "read.js")
			}
			if has("data-write") || has("data-write-host") {
				want = append(want, "native-form.js")
			}
			want = append(want, tc.widgets...)
			if has("data-requires-js") {
				want = append(want, "requires_js.js")
			}
			// 清空操作来自按需读取的清单片段，确认框依赖由静态面板声明。
			if has("data-saved-panel") {
				want = append(want, "primitives.js", "confirm.js")
			}
			if scanning {
				want = append(want, "index.js")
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

// 同一份已解码文档先关后开、切站再关，组件自身选项不能因上次编译而丢失或外泄。
func TestOptionalComponentFeatureIntersection(t *testing.T) {
	set, sources := crosscheckSet(t), realUISources(t)
	doc, err := ParsePage([]byte(`{"settings":{"layout":{"mode":"full"}},"root":[
 {"id":"account","type":"core.userForms","props":{"showGiftCard":true,"showMemberContent":true,"showLoyalty":true,"showAffiliate":true,"showSubscription":true,"showFunnel":true}},
 {"id":"add","type":"core.addToCart","props":{"showCompare":true,"showRecentlyViewed":true,"showShippingProgress":true}},
 {"id":"cart","type":"core.cartIcon","props":{"showWishlist":true,"showRecentlyViewed":true,"showShippingProgress":true}},
 {"id":"checkout","type":"core.checkoutForm","props":{"showGiftCard":true,"showShippingProgress":true}}]}`))
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name string
		mask projectcontract.FeatureSet
	}{
		{"全关", 0}, {"只开礼品卡", projectcontract.FeatureGiftCard}, {"只开心愿单", projectcontract.FeatureWishlist}, {"只开对比", projectcontract.FeatureCompare}, {"只开最近浏览", projectcontract.FeatureRecentlyViewed}, {"只开免邮", projectcontract.FeatureShippingProgress}, {"全开", projectcontract.FeatureAll}, {"再关闭", 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			page, err := Compile(doc, WithComponentSet(set), WithCompileMode(CompileModePublish), WithUISources(sources), WithUIStyle(templates.UICSS()),
				WithProjectID("project-1"), WithRenderAttachment(commerceport.CheckoutOption(checkoutCountries())), WithRenderAttachment(commerceport.FeatureOption(tc.mask)),
				WithArchiveEntity("product", "current-product"), WithContentResolver(variantFixtureResolver{}))
			if err != nil {
				t.Fatal(err)
			}
			body := renderOrFatal(t, page)
			has := tc.mask.Has
			saved := has(projectcontract.FeatureWishlist | projectcontract.FeatureCompare)
			business := has(projectcontract.FeatureGiftCard | projectcontract.FeatureMemberContent | projectcontract.FeatureLoyalty | projectcontract.FeatureAffiliate | projectcontract.FeatureSubscription | projectcontract.FeatureFunnel)
			for token, want := range map[string]bool{
				"data-recent-form": has(projectcontract.FeatureRecentlyViewed), "shippingProgress=true": has(projectcontract.FeatureShippingProgress), `name="shippingProgress"`: has(projectcontract.FeatureShippingProgress),
				"data-user-business-nav": business, "/api/site/membership/card": has(projectcontract.FeatureMemberContent),
				"/api/site/giftcards/card": has(projectcontract.FeatureGiftCard), "/api/site/loyalty/card": has(projectcontract.FeatureLoyalty),
				"/api/site/affiliate/card": has(projectcontract.FeatureAffiliate), "/api/site/subscription/card": has(projectcontract.FeatureSubscription),
				"/api/site/funnel/card": has(projectcontract.FeatureFunnel), "data-gift-pay": has(projectcontract.FeatureGiftCard),
				"data-saved-panel": saved, `data-saved-picker="wishlist"`: false, `data-saved-picker="compare"`: has(projectcontract.FeatureCompare),
				"wishlist=true": has(projectcontract.FeatureWishlist), "compare=true": has(projectcontract.FeatureCompare),
			} {
				if strings.Contains(page.HTML, token) != want {
					t.Errorf("标记 %s 预期存在=%v", token, want)
				}
			}
			for token, want := range map[string]bool{"[data-member-text]": has(projectcontract.FeatureMemberContent), ".sky-recent": has(projectcontract.FeatureRecentlyViewed), "[data-shipping-progress]": has(projectcontract.FeatureShippingProgress), ".sky-saved": saved, "[data-user-business-result]": business} {
				if strings.Contains(body, token) != want {
					t.Errorf("样式 %s 预期存在=%v", token, want)
				}
			}
			for file, want := range map[string]bool{"site-recent.js": has(projectcontract.FeatureRecentlyViewed), "site-business.js": business, "site-saved.js": saved, "confirm.js": saved, "site-gift-payment.js": has(projectcontract.FeatureGiftCard)} {
				if sources[file] == "" || strings.Contains(body, sources[file]) != want {
					t.Errorf("资源 %s 预期存在=%v", file, want)
				}
			}
		})
	}
	defaults := crosscheckCompile(t, set, []*core.Node{probeNode("empty", "core.userForms", "{}")}, WithCompileMode(CompileModePublish), WithUISources(sources), WithProjectID("project-1"), WithRenderAttachment(commerceport.FeatureOption(projectcontract.FeatureAll)))
	body := renderOrFatal(t, defaults)
	for _, file := range []string{"site-business.js", "site-saved.js", "read.js", "confirm.js"} {
		if strings.Contains(body, sources[file]) {
			t.Errorf("未选择任何扩展时不得加载 %s", file)
		}
	}
}
