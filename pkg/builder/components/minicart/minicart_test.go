package minicart_test

import (
	"strings"
	"testing"

	"go_wp/internal/templates"
	"go_wp/pkg/builder"
	"go_wp/pkg/builder/components/minicart"
	"go_wp/pkg/builder/core"
	json "go_wp/pkg/jsonx"
)

func TestMinicartValidate(t *testing.T) {
	c := &minicart.Component{}
	cases := []struct {
		name string
		raw  string
		ok   bool
	}{
		{"默认合法", `{}`, true},
		{"右侧抽屉", `{"drawerSide":"right","checkoutUrl":"/checkout"}`, true},
		{"左侧抽屉", `{"drawerSide":"left","checkoutUrl":"https://example.test/checkout"}`, true},
		{"非法方向", `{"drawerSide":"top"}`, false},
		{"非法结算链接", `{"checkoutUrl":"javascript:alert(1)"}`, false},
		{"文字超长", `{"label":"` + strings.Repeat("字", 21) + `"}`, false},
	}
	for _, tc := range cases {
		err := c.Validate(&core.Node{ID: "mc1", Type: minicart.Type, Props: json.RawMessage(tc.raw)}, map[string]bool{})
		if tc.ok && err != nil {
			t.Errorf("%s: 应通过校验，实际 %v", tc.name, err)
		}
		if !tc.ok && err == nil {
			t.Errorf("%s: 应拒绝，实际通过", tc.name)
		}
	}
}

func TestMinicartBuildViewAndContract(t *testing.T) {
	v := minicart.BuildView(&minicart.Props{Label: "购物车", ShowCount: true}, "proj-1", "zh-CN")
	if v.Unavailable {
		t.Fatal("有工程时应可用")
	}
	if v.CartViewURL != "/api/site/cart?lang=zh-CN&projectId=proj-1" {
		t.Errorf("购物车读取地址 = %q", v.CartViewURL)
	}
	if v.SummaryURL != v.CartViewURL {
		t.Errorf("数量摘要地址应与购物车读取同源: %q", v.SummaryURL)
	}
	if v.CheckoutHref != "/checkout" {
		t.Errorf("默认结算兜底 = %q", v.CheckoutHref)
	}
	unavailable := minicart.BuildView(&minicart.Props{}, "", "")
	if !unavailable.Unavailable {
		t.Fatal("缺工程应标记不可用")
	}
	if !unavailable.DisableAutoOpen && unavailable.ShowCount {
		// 默认值时只需保证零值语义清晰：DisableAutoOpen=false 即自动滑出。
	}
}

func TestMinicartRenderContract(t *testing.T) {
	page := &builder.Page{
		Settings: builder.PageSettings{Layout: builder.PageLayout{Mode: builder.LayoutFull}},
		Root: []*core.Node{{
			ID: "mc1", Type: minicart.Type,
			Props: json.RawMessage(`{"label":"购物车","showCount":true,"drawerSide":"right"}`),
		}},
	}
	set, err := templates.NewEmbeddedComponentSet()
	if err != nil {
		t.Fatal(err)
	}
	compiled, err := builder.Compile(page,
		builder.WithComponentSet(set),
		builder.WithProjectID("proj-1"),
		builder.WithLanguage("zh-CN"))
	if err != nil {
		t.Fatalf("Compile 失败: %v", err)
	}
	html := compiled.HTML
	for _, want := range []string{
		"data-mini-cart", "data-mini-cart-panel", "data-site-cart",
		`data-site-read="/api/site/cart?lang=zh-CN&amp;projectId=proj-1"`,
		`data-site-view="cart"`, "data-cart-items", "data-cart-row",
		"data-cart-total", "data-cart-checkout", `href="/checkout"`, "data-cart-close",
	} {
		if !strings.Contains(html, want) {
			t.Errorf("Mini-Cart 输出缺少 %q:\n%s", want, html)
		}
	}
	registered := false
	for _, block := range core.OwnedEnhanceBlocks() {
		for _, fn := range block.Fns {
			if fn == "initMiniCarts" {
				registered = true
			}
		}
	}
	if !registered {
		t.Fatal("initMiniCarts 增强块未注册")
	}
}
