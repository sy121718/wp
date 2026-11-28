package carticon

import (
	"bytes"
	"strings"
	"testing"

	"github.com/CloudyKit/jet/v6"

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
	set := jet.NewSet(loader, jet.WithTemplateNameExtensions([]string{"", ".jet"}))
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

func TestCartIconFallbackWithoutTranslation(t *testing.T) {
	v := BuildView(&Props{}, "proj-1", "zh-CN")
	html, _ := renderCartIconText(t, v, nil)
	if !strings.Contains(html, "aria-label=\"购物车\"") {
		t.Errorf("无译文时应落中文兜底\nHTML=%s", html)
	}
}
