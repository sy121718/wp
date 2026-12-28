package addtocart

import (
	"bytes"
	"strings"
	"testing"

	jet "go_wp/pkg/view/engine"
	jetpkg "go_wp/pkg/view/jet"

	"go_wp/pkg/builder/core"
)

type addToCartTestData struct {
	Classes string
	NodeID  string
	V       View
}

// renderAddToCartText 渲染真实模板，记录模板请求过的词条 key。
func renderAddToCartText(t *testing.T, v View, translate map[string]string) (string, map[string]bool) {
	t.Helper()
	src, ok := core.OwnedTemplate("add_to_cart")
	if !ok {
		t.Fatal("add_to_cart 模板未在 core 注册")
	}
	loader := jet.NewInMemLoader()
	loader.Set("add_to_cart", src)
	panel, _ := core.OwnedTemplate("saved_panel")
	recent, _ := core.OwnedTemplate("recent_panel")
	loader.Set("recent_panel", recent)
	loader.Set("saved_panel", panel)
	set := jetpkg.NewJetSetFromLoader(loader)
	tpl, err := set.GetTemplate("add_to_cart")
	if err != nil {
		t.Fatalf("GetTemplate: %v", err)
	}
	asked := map[string]bool{}
	vars := jet.VarMap{}
	vars.Set("t", func(key, fallback string) string {
		asked[key] = true
		if got, ok := translate[key]; ok {
			return got
		}
		return fallback
	})
	var buf bytes.Buffer
	if err := tpl.Execute(&buf, vars, addToCartTestData{Classes: "sky-c-a1", NodeID: "a1", V: v}); err != nil {
		t.Fatalf("Execute: %v", err)
	}
	return buf.String(), asked
}

func TestAddToCartTextComesFromTemplateT(t *testing.T) {
	v, err := BuildView(&Props{ShowQuantity: true}, baseContent(), "proj-1", "en-US")
	if err != nil {
		t.Fatalf("BuildView: %v", err)
	}
	html, asked := renderAddToCartText(t, v, map[string]string{
		"addcartbtn":   "Add to cart",
		"buyQuote":     "Check price",
		"variantaria":  "Choose a variant",
		"cartnoscript": "Enable JavaScript to use the cart.",
	})

	for _, want := range []string{"Add to cart", "Check price", "aria-label=\"Choose a variant\"", "Enable JavaScript to use the cart."} {
		if !strings.Contains(html, want) {
			t.Errorf("模板文案缺失 %q\nHTML=%s", want, html)
		}
	}
	for _, key := range []string{"addcartbtn", "buyQuote", "variantaria", "cartnoscript"} {
		if !asked[key] {
			t.Errorf("模板没用短 key %q 取词，实际请求 %v", key, asked)
		}
	}
}

func TestAddToCartUnavailableTextFromTemplateT(t *testing.T) {
	content := stubContent{"product.options": optionsJSON, "product.variants": "[]"}
	v, err := BuildView(baseProps(), content, "proj-1", "en-US")
	if err != nil {
		t.Fatalf("BuildView: %v", err)
	}
	if !v.Unavailable {
		t.Fatal("无可购买规格应进入禁用分支")
	}
	html, asked := renderAddToCartText(t, v, map[string]string{"addcartunavail": "This product is currently unavailable."})
	if !strings.Contains(html, ">This product is currently unavailable.<") {
		t.Errorf("禁用提示应取词条译文\nHTML=%s", html)
	}
	if !asked["addcartunavail"] {
		t.Error("模板必须用短 key 取禁用提示")
	}
}

func TestAddToCartFallbackWithoutTranslation(t *testing.T) {
	v, err := BuildView(baseProps(), baseContent(), "proj-1", "")
	if err != nil {
		t.Fatalf("BuildView: %v", err)
	}
	html, _ := renderAddToCartText(t, v, nil)
	if !strings.Contains(html, ">加入购物车<") {
		t.Errorf("无译文时应落中文兜底\nHTML=%s", html)
	}
}
