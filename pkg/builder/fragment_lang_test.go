package builder

import (
	"maps"
	"net/url"
	"strings"
	"testing"

	"golang.org/x/net/html"
)

const fragLangDoc = `{
  "settings": {"layout": {"mode": "full"}, "seo": {"title": "片段", "description": "片段"}},
  "root": [
    {"id": "p1", "type": "core.productSelector", "props": {"productSource": "current", "optionsField": "product.options", "variantsField": "product.variants"}},
    {"id": "a1", "type": "core.addToCart", "props": {}}
  ]
}`

const (
	fragLangOptions  = `[{"key":"color","name":"颜色","values":[{"key":"red","label":"红"},{"key":"blue","label":"蓝"}]}]`
	fragLangVariants = `[{"id":"var-1","sku":"a-1","price":"99","enabled":true,"options":{"color":"red"}},` +
		`{"id":"var-2","sku":"a-2","price":"129","enabled":true,"options":{"color":"blue"}}]`
)

type fragLangResolver struct{}

func (fragLangResolver) ResolveString(field string) (string, error) {
	switch field {
	case "product.name":
		return "衬衫", nil
	case "product.options":
		return fragLangOptions, nil
	case "product.variants":
		return fragLangVariants, nil
	}
	return "", nil
}

func compileFragLangDoc(t *testing.T, opts ...CompileOption) string {
	t.Helper()
	p, err := ParsePage([]byte(fragLangDoc))
	if err != nil {
		t.Fatalf("ParsePage: %v", err)
	}
	opts = append([]CompileOption{
		WithComponentSet(i18nTestComponentSet(t)),
		WithContentResolver(fragLangResolver{}),
		WithArchiveEntity("product", "current-product"),
	}, opts...)
	res, err := Compile(p, opts...)
	if err != nil {
		t.Fatalf("Compile: %v", err)
	}
	return res.HTML
}

func TestCompileFragmentURLsCarryBuildLang(t *testing.T) {
	for _, lang := range []string{"en-US", "ja"} {
		t.Run(lang, func(t *testing.T) {
			assertFragmentReadLang(t, compileFragLangDoc(t, WithLanguage(lang), WithProjectID("proj-1")), lang)
		})
	}
}

func TestCompileFragmentURLsUseDefaultLangWhenUnset(t *testing.T) {
	assertFragmentReadLang(t, compileFragLangDoc(t, WithProjectID("proj-1")), "zh-CN")
}

// 产品价格/库存保留结构化事实读口；购物车状态与购买选项读取固定HTML片段。
func assertFragmentReadLang(t *testing.T, markup, lang string) {
	t.Helper()
	tree, err := html.Parse(strings.NewReader(markup))
	if err != nil {
		t.Fatal(err)
	}
	seen := map[[2]string]int{}
	sessions := 0
	for n := range tree.Descendants() {
		a := formFieldAttrs(n)
		if a["data-site-view"] == "visitorSession" {
			if a["data-site-read"] != "/api/site/user/session" {
				t.Fatal("访客身份须使用独立会话读口")
			}
			sessions++
			continue
		}
		if a["data-site-view"] != "" {
			view := a["data-site-view"]
			u, err := url.ParseRequestURI(a["data-site-read"])
			if err != nil {
				t.Fatal(err)
			}
			q := u.Query()
			variant := a["data-variant-id"]
			if u.Path != "/api/site/product/variants" || u.IsAbs() || u.Host != "" || q.Get("lang") != lang || q.Get("projectId") != "proj-1" || q.Get("variantIds") != variant {
				t.Errorf("%s的规格读取语言/范围不符:%s", view, u)
			}
			seen[[2]string{view, variant}]++
		}
		key, path := "", ""
		if _, ok := a["data-cart-state-reader"]; ok {
			key, path = "cartHTMLState", "/api/site/cart/ui/state"
		}
		if _, ok := a["data-purchase-options"]; ok {
			key, path = "purchaseOptions", "/api/site/product/purchase-options"
		}
		if key == "" {
			continue
		}
		u, err := url.ParseRequestURI(a["data-read-src"])
		if err != nil {
			t.Fatal(err)
		}
		q := u.Query()
		if u.Path != path || u.IsAbs() || u.Host != "" || q.Get("lang") != lang || a["data-read-target"] != "this" || a["data-read-swap"] != "innerHTML" {
			t.Errorf("%s HTML读取的语言/交换契约不符:%s", key, u)
		}
		if key == "cartHTMLState" && q.Get("projectId") != "proj-1" {
			t.Error("购物车片段缺工程范围")
		}
		if key == "purchaseOptions" && (q.Get("productId") != "current-product" || a["data-read-include"] != "#purchase-a1") {
			t.Error("购买选项须带容器身份与真实表单的规格选择")
		}
		seen[[2]string{key, ""}]++
	}
	want := map[[2]string]int{{"variantPrice", "var-1"}: 1, {"variantStock", "var-1"}: 1, {"variantPrice", "var-2"}: 1, {"variantStock", "var-2"}: 1, {"cartHTMLState", ""}: 1, {"purchaseOptions", ""}: 1}
	if !maps.Equal(seen, want) || sessions != 1 {
		t.Errorf("实际宿主与契约不符: got=%v sessions=%d want=%v", seen, sessions, want)
	}
}
