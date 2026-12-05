package checkoutform

import (
	"bytes"
	"strings"
	"testing"

	jet "go_wp/pkg/view/engine"
	jetpkg "go_wp/pkg/view/jet"

	"go_wp/pkg/builder/core"
)

type checkoutTestData struct {
	Classes string
	NodeID  string
	V       View
}

// renderCheckoutText 渲染真实模板，记录模板请求过的词条 key。
func renderCheckoutText(t *testing.T, v View, translate map[string]string) (string, map[string]bool) {
	t.Helper()
	src, ok := core.OwnedTemplate("checkoutform")
	if !ok {
		t.Fatal("checkoutform 模板未在 core 注册")
	}
	loader := jet.NewInMemLoader()
	loader.Set("checkoutform", src)
	set := jetpkg.NewJetSetFromLoader(loader, false, []string{"", ".jet"})
	tpl, err := set.GetTemplate("checkoutform")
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
	if err := tpl.Execute(&buf, vars, checkoutTestData{Classes: "sky-c-k1", NodeID: "k1", V: v}); err != nil {
		t.Fatalf("Execute: %v", err)
	}
	return buf.String(), asked
}

func TestCheckoutTextComesFromTemplateT(t *testing.T) {
	view, err := BuildView(&Props{}, testContext())
	if err != nil {
		t.Fatalf("BuildView: %v", err)
	}
	view.HasBackAction = true
	view.BackAction = core.ResolvedAction{URL: "/cart"}
	html, asked := renderCheckoutText(t, view, map[string]string{
		"grpcontact":     "Contact information",
		"grpshipping":    "Shipping address",
		"couponlabel":    "Coupon code",
		"couponph":       "Enter a coupon code",
		"checkoutsubmit": "Place order",
		"checkoutback":   "Back to cart",
	})

	for _, want := range []string{">Contact information<", "Coupon code", "Enter a coupon code", ">Place order<", ">Back to cart<"} {
		if !strings.Contains(html, want) {
			t.Errorf("模板文案缺失 %q\nHTML=%s", want, html)
		}
	}
	for _, key := range []string{"grpcontact", "couponlabel", "couponph", "checkoutsubmit", "checkoutback"} {
		if !asked[key] {
			t.Errorf("模板没用短 key %q 取词，实际请求 %v", key, asked)
		}
	}
}

func TestCheckoutNoticeFromTemplateT(t *testing.T) {
	view, err := BuildView(&Props{}, &core.RenderContext{})
	if err != nil {
		t.Fatalf("BuildView: %v", err)
	}
	if !view.Unavailable {
		t.Fatal("缺工程应进入不可用分支")
	}
	html, asked := renderCheckoutText(t, view, map[string]string{"checkoutunavail": "Checkout unavailable (site project not resolved)"})
	if !strings.Contains(html, ">Checkout unavailable (site project not resolved)<") {
		t.Errorf("降级提示应取词条译文\nHTML=%s", html)
	}
	if !asked["checkoutunavail"] {
		t.Error("模板必须用短 key 取降级提示")
	}
}

func TestCheckoutFallbackWithoutTranslation(t *testing.T) {
	view, err := BuildView(&Props{}, testContext())
	if err != nil {
		t.Fatalf("BuildView: %v", err)
	}
	html, _ := renderCheckoutText(t, view, nil)
	for _, want := range []string{">联系信息<", ">提交订单<"} {
		if !strings.Contains(html, want) {
			t.Errorf("无译文应落中文兜底 %q\nHTML=%s", want, html)
		}
	}
}
