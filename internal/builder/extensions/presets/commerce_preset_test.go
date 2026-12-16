package presets

import (
	"context"
	commerceport "go_wp/internal/builder/commerceport"
	"maps"
	"strings"
	"testing"

	"golang.org/x/net/html"
	"golang.org/x/net/html/atom"

	"go_wp/internal/templates"
	"go_wp/pkg/builder"
)

func TestCommercePresetCompilesWithoutSiteSlots(t *testing.T) {
	raw, err := (BusinessPresetRegistry{}).ResolvePreset(context.Background(), "commerce.cart-checkout", 1)
	if err != nil {
		t.Fatal(err)
	}
	page, err := builder.ParsePage(raw)
	if err != nil {
		t.Fatal(err)
	}
	set, err := templates.NewEmbeddedComponentSet()
	if err != nil {
		t.Fatal(err)
	}
	result, err := builder.Compile(page, builder.WithCompileMode(builder.CompileModePublish), builder.WithComponentSet(set), builder.WithProjectID("commerce-project"), builder.WithRenderAttachment(commerceport.CheckoutOption(checkoutCountries())))
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		`data-cart-icon="inline"`, `data-component-instance="commerce-cart"`,
		`data-component-part="cart"`,
		`data-component-instance="commerce-checkout"`, `data-component-part="checkout"`,
		`data-component-part="result"`,
		`data-component-action="checkout"`, `data-action-instance="commerce-checkout"`,
		`data-component-action="back"`, `data-action-instance="commerce-cart"`,
		`data-component-action="success"`, `data-action-kind="local"`, `data-action-part="result"`,
	} {
		if !strings.Contains(result.HTML, want) {
			t.Errorf("完整预设缺少 %s", want)
		}
	}
	tree, err := html.Parse(strings.NewReader(result.HTML))
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]int{}
	for node := range tree.Descendants() {
		if node.DataAtom != atom.Form {
			continue
		}
		a := map[string]string{}
		for _, attr := range node.Attr {
			a[attr.Key] = attr.Val
		}
		if _, write := a["data-write"]; !write || a["data-write"] != "" || a["data-write-session"] != "visitor" || a["method"] != "post" || a["action"] != a["hx-post"] || a["hx-target"] != "find [data-cart-result]" || a["hx-swap"] != "innerHTML" {
			t.Errorf("预设表单未声明同源访客 HTMX 写入与本表单交换区：%v", a)
		}
		got[a["hx-post"]]++
	}
	// 更新和移除分别拥有自己的表单，但两者都走数量端点。
	wantPosts := map[string]int{"/api/site/cart/ui/quantity": 2, "/api/site/cart/ui/clear": 1, "/api/site/cart/ui/checkout": 1}
	if !maps.Equal(got, wantPosts) {
		t.Errorf("预设写路由不符：得到 %v，期望 %v", got, wantPosts)
	}
	for _, old := range []string{`href="/cart`, `href="/checkout`, `/fragments/cart`, `HX-Redirect`, `data-write-handler`, `data-write-url`, `data-write-extra`} {
		if strings.Contains(result.HTML, old) {
			t.Errorf("完整预设仍含隐式旧出口 %s", old)
		}
	}
}

func checkoutCountries() []commerceport.CheckoutCountry {
	return []commerceport.CheckoutCountry{
		{Code: "CN", Label: "中国"},
		{Code: "US", Label: "美国"},
		{Code: "JP", Label: "日本"},
	}
}
