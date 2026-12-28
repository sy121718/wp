package builder

import (
	"errors"
	commerceport "go_wp/internal/builder/commerceport"
	projectcontract "go_wp/internal/module/project/contract"
	"go_wp/internal/templates"
	"go_wp/pkg/builder/core"
	json "go_wp/pkg/jsonx"
	"strings"
	"testing"
)

type addToCartResolver map[string]string

func (r addToCartResolver) ResolveString(field string) (string, error) { return r[field], nil }
func addToCartDoc(t *testing.T, props map[string]any) *Page {
	t.Helper()
	raw, err := json.Marshal(props)
	if err != nil {
		t.Fatal(err)
	}
	return &Page{Settings: PageSettings{Layout: PageLayout{Mode: LayoutFull}}, Root: []*core.Node{{ID: "buy", Type: "core.addToCart", Props: raw}}}
}
func TestAddToCartCompilesBuyerChoiceForCurrentProduct(t *testing.T) {
	set, err := templates.NewEmbeddedComponentSet()
	if err != nil {
		t.Fatal(err)
	}
	res := addToCartResolver{"product.options": `[{"key":"color","name":"颜色","values":[{"key":"red","label":"红色"},{"key":"blue","label":"蓝色"}]}]`, "product.variants": `[{"id":"v-red","enabled":true,"options":{"color":"red"}},{"id":"v-blue","enabled":true,"options":{"color":"blue"}},{"id":"v-off","enabled":false}]`}
	page := addToCartDoc(t, map[string]any{"label": "马上买", "showQuantity": true, "showWishlist": true, "showCompare": true})
	compiled, err := Compile(page, WithComponentSet(set), WithRenderAttachment(commerceport.FeatureOption(projectcontract.FeatureWishlist|projectcontract.FeatureCompare)), WithContentResolver(res), WithProjectID("proj-9"), WithArchiveEntity("product", "product-current"))
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`data-component-instance="buy"`, `action="/api/site/cart/ui/add"`, `data-write-target="result"`, `data-write-session="visitor"`, `<div data-cart-result data-write-result></div>`, `<div data-write-status role="status" hidden></div>`, `name="projectId" value="proj-9"`, `<select class="form-select form-select--lg" name="variantId" aria-label="请选择规格" required>`, `<option value="">请选择规格</option>`, `value="v-red"`, `value="v-blue"`, `data-purchase-options`, `>马上买<`} {
		if !strings.Contains(compiled.HTML, want) {
			t.Errorf("缺少 %s: %s", want, compiled.HTML)
		}
	}
	if strings.Contains(compiled.HTML, "v-off") || strings.Count(compiled.HTML, `<form `) != 3 || strings.Count(compiled.HTML, `action="/api/site/cart/ui/add"`) != 1 || strings.Count(compiled.HTML, `action="/api/site/cart/ui/saved"`) != 2 {
		t.Fatalf("当前商品须有独立的加购、心愿单和对比表单，停用规格不得进入: %s", compiled.HTML)
	}
}

// 每种购物组件单独发布也须带齐读写依赖，不能借同页其他组件的声明才能工作。
func TestCartWidgetsSelectTheirOwnCompiledAssets(t *testing.T) {
	set, err := templates.NewEmbeddedComponentSet()
	if err != nil {
		t.Fatal(err)
	}
	sources := realUISources(t)
	enhance := crosscheckEnhanceSource(t)
	for _, tc := range []struct{ kind, props, marker string }{
		{"core.addToCart", `{}`, `action="/api/site/cart/ui/add"`},
		{"core.cartIcon", `{"mode":"dropdown","showCount":true}`, `id="cart-count-component"`},
		{"core.checkoutForm", `{}`, `action="/api/site/cart/ui/checkout"`},
	} {
		t.Run(tc.kind, func(t *testing.T) {
			page := &Page{Settings: PageSettings{Layout: PageLayout{Mode: LayoutFull}}, Root: []*core.Node{{ID: "component", Type: tc.kind, Props: json.RawMessage(tc.props)}}}
			cp, err := Compile(page, WithCompileMode(CompileModePublish), WithComponentSet(set), WithProjectID("project"), WithArchiveEntity("product", "product"), WithContentResolver(addToCartResolver{"product.options": "[]", "product.variants": `[{"id":"variant","enabled":true}]`}), WithRenderAttachment(commerceport.CheckoutOption(checkoutCountries())), WithEnhanceSource(enhance), WithUISources(sources), WithUIStyle(templates.UICSS()))
			if err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(cp.HTML, tc.marker) {
				t.Fatalf("组件模板未输出 %s", tc.marker)
			}
			doc, err := RenderDocument(cp)
			if err != nil {
				t.Fatal(err)
			}
			if tc.kind == "core.cartIcon" && (!strings.Contains(cp.HTML, `data-cart-read`) || !strings.Contains(doc, "function initCartIconPanels()")) {
				t.Fatal("角标必须同时携带真实购物车面板模板和开合增强")
			}
			for _, file := range []string{"site-data.js", "request.js", "native-form.js", "site-commerce.js"} {
				if strings.Count(doc, strings.TrimSpace(sources[file])) != 1 {
					t.Errorf("独立产物未恰好包含一份 %s", file)
				}
			}
		})
	}
}

func TestAddToCartRequiresProductArchiveEvenWithArbitraryContent(t *testing.T) {
	set, err := templates.NewEmbeddedComponentSet()
	if err != nil {
		t.Fatal(err)
	}
	for _, kind := range []string{"", "article"} {
		page := addToCartDoc(t, map[string]any{})
		opts := []CompileOption{WithComponentSet(set), WithProjectID("p"), WithContentResolver(addToCartResolver{"product.options": "[]", "product.variants": `[{"id":"other","enabled":true}]`}), WithArchiveEntity(kind, "other")}
		preview, err := Compile(page, append(opts, WithCompileMode(CompileModePreview))...)
		if err != nil || !strings.Contains(preview.HTML, `data-sky-incomplete="true"`) {
			t.Fatalf("非商品上下文应局部提示: %v", err)
		}
		if _, err := Compile(page, append(opts, WithCompileMode(CompileModePublish))...); !errors.Is(err, core.ErrIncompleteNode) {
			t.Fatalf("发布必须拒绝非当前商品上下文: %v", err)
		}
	}
}
func TestAddToCartRejectsRetiredProductWiring(t *testing.T) {
	set, err := templates.NewEmbeddedComponentSet()
	if err != nil {
		t.Fatal(err)
	}
	for _, props := range []map[string]any{{"productSource": "specific", "productId": "another"}, {"variantId": "fixed"}, {"currency": "¥"}} {
		if _, err := Compile(addToCartDoc(t, props), WithComponentSet(set), WithCompileMode(CompileModePreview)); err == nil || !strings.Contains(err.Error(), "改为当前商品加购") {
			t.Fatalf("旧接线必须明确清理: %v", err)
		}
	}
}

func TestAddToCartUnavailableCurrentProductKeepsPublishedPage(t *testing.T) {
	set, err := templates.NewEmbeddedComponentSet()
	if err != nil {
		t.Fatal(err)
	}
	for _, variants := range []string{`[]`, `[{"id":"off","enabled":false}]`} {
		page := addToCartDoc(t, map[string]any{"showQuantity": true})
		page.Root = append([]*core.Node{{ID: "context", Type: "core.heading", Props: json.RawMessage(`{"text":"合法当前商品仍显示"}`)}}, page.Root...)
		compiled, err := Compile(page, WithComponentSet(set), WithCompileMode(CompileModePublish), WithProjectID("proj-9"), WithArchiveEntity("product", "product-current"), WithContentResolver(addToCartResolver{"product.options": "[]", "product.variants": variants}))
		if err != nil {
			t.Fatal(err)
		}
		for _, want := range []string{"合法当前商品仍显示", `type="button" disabled`, `role="status">当前商品暂不可购买</p>`} {
			if !strings.Contains(compiled.HTML, want) {
				t.Fatalf("禁用态缺少%s: %s", want, compiled.HTML)
			}
		}
		for _, bad := range []string{`<form `, `data-write=`, `data-site-read=`, `data-requires-js`, `sky-incomplete`, `name="variantId"`, `name="quantity"`} {
			if strings.Contains(compiled.HTML, bad) {
				t.Fatalf("不可购商品不得输出%s: %s", bad, compiled.HTML)
			}
		}
	}
}
