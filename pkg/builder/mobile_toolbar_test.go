package builder

import (
	"strings"
	"testing"
)

func TestMobileToolbarRenderAndValidation(t *testing.T) {
	doc, err := ParsePage([]byte(`{"settings":{"layout":{"mode":"full"}},"root":[{"id":"h","type":"core.heading","props":{"text":"首页","tag":"h1"}}]}`))
	if err != nil {
		t.Fatal(err)
	}

	theme := DefaultThemeSettings()
	theme.MobileToolbar.Enabled = "mobile"
	theme.MobileToolbar.Items = "home,shop,cart,account"
	theme.MobileToolbar.ShowLabels = "on"
	theme.MobileToolbar.Scheme = "dark"

	if err := ValidateThemeSettings(theme); err != nil {
		t.Fatalf("合法移动端底部栏未通过校验: %v", err)
	}

	set := i18nTestComponentSet(t)
	cp, err := Compile(doc,
		WithComponentSet(set),
		WithCompileMode(CompileModePublish),
		WithThemeSettings(theme),
		WithProjectID("proj-1"),
		WithCurrentPath("/shop"),
		WithTranslator(func(key, fallback string) string { return fallback }),
	)
	if err != nil {
		t.Fatalf("编译失败: %v", err)
	}

	if !strings.Contains(cp.HTML, `class="sky-mobile-bar sky-mobile-bar--mobile sky-mobile-bar--dark"`) {
		t.Fatalf("缺少移动端底部栏导航结构: %s", cp.HTML)
	}
	if !strings.Contains(cp.HTML, `href="/shop" aria-current="page"`) {
		t.Fatalf("当前页 /shop 未标记 aria-current=page: %s", cp.HTML)
	}
	if !strings.Contains(cp.HTML, `href="/account"`) || !strings.Contains(cp.HTML, `我的`) {
		t.Fatalf("缺少个人中心入口 /account: %s", cp.HTML)
	}
	if !strings.Contains(cp.HTML, `data-site-view="cartCount"`) || !strings.Contains(cp.HTML, `data-project-id="proj-1"`) {
		t.Fatalf("缺少实时购物车角标标记: %s", cp.HTML)
	}
	if _, ok := cp.Features.Attrs()["data-site-cart"]; !ok {
		t.Fatal("启用购物车底栏按钮后必须声明 data-site-cart 特征以注入运行脚本")
	}
	if !strings.Contains(cp.CSS, ".sky-mobile-bar") {
		t.Fatal("样式缺少 .sky-mobile-bar")
	}

	off := DefaultThemeSettings()
	off.MobileToolbar.Enabled = "off"
	cpOff, err := Compile(doc, WithComponentSet(set), WithThemeSettings(off), WithCompileMode(CompileModePublish))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(cpOff.HTML, "sky-mobile-bar") {
		t.Fatal("关闭底部栏后不应输出 .sky-mobile-bar")
	}

	canvas, err := Compile(doc, WithComponentSet(set), WithThemeSettings(theme), WithCanvasSlotFrames())
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(canvas.HTML, "sky-mobile-bar") {
		t.Fatal("画布帧模式下不应注入底部栏遮挡编辑槽位")
	}

	bad := DefaultThemeSettings()
	bad.MobileToolbar.Items = "home,unknown"
	if err := ValidateThemeSettings(bad); err == nil {
		t.Fatal("非法底栏项应被拒绝")
	}
}
