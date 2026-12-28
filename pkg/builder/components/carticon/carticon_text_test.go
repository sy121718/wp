package carticon

import (
	"bytes"
	"strings"
	"testing"

	jet "go_wp/pkg/view/engine"
	jetpkg "go_wp/pkg/view/jet"

	"go_wp/pkg/builder/core"
)

// renderCartIconText 渲染真实模板，记录模板请求过的词条 key。
func renderCartIconText(t *testing.T, v View, translate map[string]string) (string, map[string]bool) {
	t.Helper()
	src, ok := core.OwnedTemplate("cart_icon")
	if !ok {
		t.Fatal("cart_icon 模板未在 core 注册")
	}
	loader := jet.NewInMemLoader()
	loader.Set("cart_icon", src)
	loader.Set("site_cart", siteCartTemplate)
	loader.Set("recent_panel", recentPanelTemplate)
	loader.Set("saved_panel", savedPanelTemplate)
	set := jetpkg.NewJetSetFromLoader(loader)
	tpl, err := set.GetTemplate("cart_icon")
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
	if err := tpl.Execute(&buf, vars, cartIconTestData{Classes: "sky-c-n1", NodeID: "n1", V: v}); err != nil {
		t.Fatalf("Execute: %v", err)
	}
	return buf.String(), asked
}

func TestCartIconTextComesFromTemplateT(t *testing.T) {
	v := BuildView(&Props{}, "proj-1", "zh-CN")
	html, asked := renderCartIconText(t, v, map[string]string{
		"cartlabel":   "Cart",
		"cartloading": "Loading your cart…",
	})

	if !strings.Contains(html, "aria-label=\"Cart\"") {
		t.Errorf("图标可访问名应取词条译文\nHTML=%s", html)
	}
	if !strings.Contains(html, ">Loading your cart…<") {
		t.Errorf("运行态文案应取词条译文\nHTML=%s", html)
	}
	if !asked["cartlabel"] || !asked["cartloading"] {
		t.Errorf("模板必须用短 key 取词，实际请求 %v", asked)
	}
}

func TestCartIconAuthorLabelSkipsInterfaceText(t *testing.T) {
	v := BuildView(&Props{Label: "我的车"}, "proj-1", "zh-CN")
	html, asked := renderCartIconText(t, v, map[string]string{"cartlabel": "Cart"})

	if !strings.Contains(html, "我的车") {
		t.Errorf("作者自定义文案应由内容翻译链路负责，模板原样输出\nHTML=%s", html)
	}
	if asked["cartlabel"] {
		t.Error("作者已给文字时不该再取界面词条（两件事各自独立）")
	}
}

func TestCartIconNoticeFromTemplateT(t *testing.T) {
	v := BuildView(&Props{}, "", "zh-CN")
	if !v.Unavailable {
		t.Fatal("缺工程应进入不可用分支")
	}
	html, asked := renderCartIconText(t, v, map[string]string{"cartnotice": "Cart unavailable"})
	if !strings.Contains(html, ">Cart unavailable<") {
		t.Errorf("降级提示应取词条译文\nHTML=%s", html)
	}
	if !asked["cartnotice"] {
		t.Error("模板必须用短 key 取降级提示")
	}
}

// 购物车行由实际 HTML 端点返回；静态组件声明读取和刷新目标，不复制业务行模板。
func TestSiteCartDeclaresHTMLFragmentReader(t *testing.T) {
	v := BuildView(&Props{}, "proj-1", "zh-CN")
	html, _ := renderCartIconText(t, v, nil)
	for _, want := range []string{`data-read-src="/api/site/cart/ui?projectId=proj-1&amp;lang=zh-CN"`, `data-read-target="this"`, `data-cart-refresh`, `data-read-target="#cart-n1"`} {
		if !strings.Contains(html, want) {
			t.Errorf("片段读取契约缺少 %q", want)
		}
	}
	if strings.Contains(html, "data-saved-panel") {
		t.Error("未配置清单时不应输出面板")
	}
	if strings.Contains(html, `data-site-view="cart"`) {
		t.Error("不能恢复旧 JSON→DOM 购物车解释器")
	}
}

// 结算按钮只在有结算动作时出现，单独构造视图验证它的取词路径。
func TestSiteCartCheckoutLabelFromTemplateT(t *testing.T) {
	v := BuildView(&Props{}, "proj-1", "zh-CN")
	v.HasCheckoutAction = true
	v.CheckoutAction = core.ResolvedAction{URL: "/checkout"}
	html, asked := renderCartIconText(t, v, map[string]string{"cartcheckout": "Checkout"})
	if !strings.Contains(html, ">Checkout<") || !asked["cartcheckout"] {
		t.Fatalf("结算按钮应取词条译文\nHTML=%s asked=%v", html, asked)
	}
}

func TestCartIconFallbackWithoutTranslation(t *testing.T) {
	v := BuildView(&Props{}, "proj-1", "zh-CN")
	html, _ := renderCartIconText(t, v, nil)
	if !strings.Contains(html, "aria-label=\"购物车\"") {
		t.Errorf("无译文时应落中文兜底\nHTML=%s", html)
	}
}
