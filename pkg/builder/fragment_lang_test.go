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

// 校验每个真实读取宿主自己的 URL；相邻组件的语言不能替代它，也不要求加购 POST 提交语言。
func assertFragmentReadLang(t *testing.T, markup, lang string) {
	t.Helper()
	tree, err := html.Parse(strings.NewReader(markup))
	if err != nil {
		t.Fatal(err)
	}
	seen := map[[2]string]int{}
	for n := range tree.Descendants() {
		a := formFieldAttrs(n)
		view := a["data-site-view"]
		if view == "" {
			continue
		}
		u, err := url.ParseRequestURI(a["data-site-read"])
		if err != nil {
			t.Fatalf("%s 的读取 URL 无效：%v", view, err)
		}
		q := u.Query()
		variant := a["data-variant-id"]
		path := "/api/site/product/variants"
		if view == "cartState" {
			path = "/api/site/cart"
		}
		if u.Path != path || u.IsAbs() || u.Host != "" || q.Get("lang") != lang || q.Get("projectId") != "proj-1" || q.Get("variantIds") != variant {
			t.Errorf("%s（规格 %q）的读 URL 应指向 %s 并携带工程与语言 %s，实际 %s", view, variant, path, lang, u)
		}
		seen[[2]string{view, variant}]++
	}
	want := map[[2]string]int{{"cartState", ""}: 1, {"variantPrice", "var-1"}: 1, {"variantStock", "var-1"}: 1, {"variantPrice", "var-2"}: 1, {"variantStock", "var-2"}: 1}
	if !maps.Equal(seen, want) {
		t.Errorf("价格、库存或购物车读宿主不符：得到 %v，期望 %v", seen, want)
	}
}
