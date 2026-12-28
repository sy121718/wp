package presets

import (
	"maps"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"golang.org/x/net/html"
	"golang.org/x/net/html/atom"

	"go_wp/internal/builder/commerceport"
	cartdto "go_wp/internal/module/cart/dto"
	"go_wp/internal/templates"
	"go_wp/pkg/builder"
	"go_wp/pkg/view"
	"go_wp/pkg/web/webtest"
)

func TestCommercePresetCompilesWithoutSiteSlots(t *testing.T) {
	page := commercePresetPage(t)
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
	// 发布页只包含结账表单，购物车明细由访客读取端点按当前会话返回。
	reader := checkCommerceForms(t, result.HTML, map[string]int{"/api/site/cart/ui/checkout": 1})
	u, err := url.Parse(reader)
	if err != nil || u.IsAbs() || u.Host != "" || u.Path != "/api/site/cart/ui" || u.Query().Get("projectId") != "commerce-project" {
		t.Fatalf("预设缺少当前工程的购物车读取入口：%q", reader)
	}
	rec := httptest.NewRecorder()
	c := webtest.Context(nil, rec)
	c.SetRenderer(templates.NewJetHTMLRender("", false))
	c.SetRequest(httptest.NewRequest(http.MethodGet, reader, nil))
	view.AttachScope(c)
	snapshot := &cartdto.CartSnapshot{
		ProjectID: u.Query().Get("projectId"), Currency: "CNY", CanCheckout: true,
		Items: []*cartdto.CartItem{{LineID: "item-1", Quantity: 2, MinimumQuantity: 1, MaxQuantity: 10, CanChangeQuantity: true, CanDelete: true}},
	}
	if err := c.Fragment("site/cart_rows.html", snapshot).Render(c); err != nil {
		t.Fatal(err)
	}
	if rec.Code != http.StatusOK || len(c.Errors()) != 0 {
		t.Fatalf("购物车片段渲染失败：%d %v", rec.Code, c.Errors())
	}
	// 更新和移除各自提交到数量端点，清空操作单独提交。
	checkCommerceForms(t, rec.Body.String(), map[string]int{"/api/site/cart/ui/quantity": 2, "/api/site/cart/ui/clear": 1})
	for _, old := range []string{`href="/cart`, `href="/checkout`, `/fragments/cart`, `HX-Redirect`, `data-write-handler`, `data-write-url`, `data-write-extra`} {
		if strings.Contains(result.HTML, old) {
			t.Errorf("完整预设仍含隐式旧出口 %s", old)
		}
	}
}

func checkCommerceForms(t *testing.T, markup string, wantPosts map[string]int) string {
	t.Helper()
	tree, err := html.Parse(strings.NewReader(markup))
	if err != nil {
		t.Fatal(err)
	}
	var reader string
	got := map[string]int{}
	for node := range tree.Descendants() {
		if node.DataAtom != atom.Form && node.DataAtom != atom.Div {
			continue
		}
		a := map[string]string{}
		for _, attr := range node.Attr {
			a[attr.Key] = attr.Val
		}
		if node.DataAtom != atom.Form {
			if a["id"] == "cart-commerce-cart" {
				if _, ok := a["data-cart-read"]; !ok || a["data-read-target"] != "this" || a["data-read-swap"] != "innerHTML" {
					t.Errorf("购物车读取宿主不符：%v", a)
				}
				reader = a["data-read-src"]
			}
			continue
		}
		if _, write := a["data-write"]; !write || a["data-write"] != "" || a["data-write-session"] != "visitor" || a["method"] != "post" || a["data-write-target"] != "result" || a["data-write-swap"] != "innerHTML" {
			t.Errorf("预设表单未声明同源访客原生写入与本表单交换区：%v", a)
		}
		got[a["action"]]++
	}
	if !maps.Equal(got, wantPosts) {
		t.Errorf("预设写路由不符：得到 %v，期望 %v", got, wantPosts)
	}
	return reader
}

func checkoutCountries() []commerceport.CheckoutCountry {
	return []commerceport.CheckoutCountry{
		{Code: "CN", Label: "中国"},
		{Code: "US", Label: "美国"},
		{Code: "JP", Label: "日本"},
	}
}
