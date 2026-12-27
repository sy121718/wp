package builder

import (
	"slices"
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
	theme.MobileToolbar.AutoHide = "on"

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

	if !strings.Contains(cp.HTML, `class="sky-mobile-bar sky-mobile-bar--mobile sky-mobile-bar--dark" data-mb-autohide="1"`) {
		t.Fatalf("缺少带下滑隐藏属性的底部栏导航结构: %s", cp.HTML)
	}
	if !strings.Contains(cp.HTML, `href="/shop" aria-current="page"`) {
		t.Fatalf("当前页 /shop 未标记 aria-current=page: %s", cp.HTML)
	}
	if !strings.Contains(cp.HTML, `href="/account"`) || !strings.Contains(cp.HTML, `我的`) {
		t.Fatalf("缺少个人中心入口 /account: %s", cp.HTML)
	}
	if !strings.Contains(cp.HTML, `data-read-src="/api/site/cart/ui/count?projectId=proj-1"`) || !strings.Contains(cp.HTML, `data-project-id="proj-1"`) {
		t.Fatalf("缺少实时购物车角标标记: %s", cp.HTML)
	}
	if _, ok := cp.Features.Attrs()["data-site-cart"]; !ok {
		t.Fatal("启用购物车底栏按钮后必须声明 data-site-cart 特征以注入运行脚本")
	}
	if !strings.Contains(cp.CSS, ".sky-mobile-bar") || !strings.Contains(cp.CSS, ".is-scroll-hidden") {
		t.Fatal("样式缺少 .sky-mobile-bar 或 .is-scroll-hidden")
	}
	if !strings.Contains(cp.MobileToolbarScript, "initMobileToolbarAutoHide") {
		t.Fatal("启用下滑隐藏时应生成滚动控制脚本")
	}
	if !slices.Contains(cp.BodyClasses, "sky-has-mobile-bar--autohide") {
		t.Fatalf("期望 body 包含 sky-has-mobile-bar--autohide，实际 %v", cp.BodyClasses)
	}

	outHTML, err := RenderDocument(cp)
	if err != nil {
		t.Fatalf("RenderDocument 失败: %v", err)
	}
	if !strings.Contains(outHTML, "initMobileToolbarAutoHide") {
		t.Fatal("渲染产物中缺少移动端底部栏下滑隐藏脚本")
	}

	// 关闭全部默认内置项，仅用自定义项 + 关闭自动隐藏
	customOnly := DefaultThemeSettings()
	customOnly.MobileToolbar.Items = MobileToolbarNoBuiltins
	customOnly.MobileToolbar.AutoHide = "off"
	customOnly.MobileToolbar.Custom = []ThemeMobileToolbarItem{
		{Label: "活动", URL: "/deals", Icon: "sparkles"},
		{Label: "客服", URL: "https://example.com/chat", Icon: "message-circle"},
	}
	if err := ValidateThemeSettings(customOnly); err != nil {
		t.Fatalf("仅保留自定义底栏项应合法: %v", err)
	}
	cpCustom, err := Compile(doc, WithComponentSet(set), WithThemeSettings(customOnly), WithCompileMode(CompileModePublish), WithCurrentPath("/deals"))
	if err != nil {
		t.Fatalf("自定义底栏编译失败: %v", err)
	}
	if strings.Contains(cpCustom.HTML, `href="/shop"`) || !strings.Contains(cpCustom.HTML, `href="/deals" aria-current="page"`) || !strings.Contains(cpCustom.HTML, `href="https://example.com/chat"`) {
		t.Fatalf("自定义项渲染结果不符合预期: %s", cpCustom.HTML)
	}
	if strings.Contains(cpCustom.HTML, `data-mb-autohide`) || cpCustom.MobileToolbarScript != "" {
		t.Fatalf("关闭下滑隐藏后不应注入 autoHide 属性或脚本")
	}
	if slices.Contains(cpCustom.BodyClasses, "sky-has-mobile-bar--autohide") {
		t.Fatalf("关闭下滑隐藏后 body 不应带 --autohide 类: %v", cpCustom.BodyClasses)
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

	// 校验非法用例
	badBuiltins := DefaultThemeSettings()
	badBuiltins.MobileToolbar.Items = "home,unknown"
	if err := ValidateThemeSettings(badBuiltins); err == nil {
		t.Fatal("非法底栏项应被拒绝")
	}
	emptyAll := DefaultThemeSettings()
	emptyAll.MobileToolbar.Items = MobileToolbarNoBuiltins
	if err := ValidateThemeSettings(emptyAll); err == nil {
		t.Fatal("内置项和自定义项同时为空应被拒绝")
	}
	badURL := DefaultThemeSettings()
	badURL.MobileToolbar.Custom = []ThemeMobileToolbarItem{{Label: "坏链接", URL: "javascript:alert(1)"}}
	if err := ValidateThemeSettings(badURL); err == nil {
		t.Fatal("危险协议链接应被拒绝")
	}
	tooMany := DefaultThemeSettings()
	tooMany.MobileToolbar.Items = "home,shop,cart,account"
	tooMany.MobileToolbar.Custom = []ThemeMobileToolbarItem{
		{Label: "1", URL: "/1"}, {Label: "2", URL: "/2"}, {Label: "3", URL: "/3"},
	}
	if err := ValidateThemeSettings(tooMany); err == nil {
		t.Fatal("超过 6 个总数限制应被拒绝")
	}
}

func TestMobileToolbarThemeToggle(t *testing.T) {
	doc, _ := ParsePage([]byte(`{"settings":{"layout":{"mode":"full"}},"root":[{"id":"h","type":"core.heading","props":{"text":"首页","tag":"h1"}}]}`))
	theme := DefaultThemeSettings()
	theme.MobileToolbar.Enabled = "mobile"
	theme.MobileToolbar.AutoHide = "off"
	theme.MobileToolbar.ThemeToggle = "on"
	theme.Colors.ColorSchemeMode = "toggle"
	cp, err := Compile(doc, WithComponentSet(i18nTestComponentSet(t)), WithThemeSettings(theme), WithCompileMode(CompileModePublish),
		WithTranslator(func(key, fallback string) string { return fallback }))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(cp.HTML, `data-sky-theme-toggle`) || !strings.Contains(cp.HTML, `sky-mb-theme-toggle`) {
		t.Fatalf("移动底栏缺少亮暗切换按钮: %s", cp.HTML)
	}
	if !strings.Contains(cp.MobileToolbarScript, "initSkyThemeToggle") {
		t.Fatal("启用亮暗切换按钮后应输出切换脚本")
	}
	html, err := RenderDocument(cp)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(html, `localStorage.getItem("theme")`) {
		t.Fatal("首屏 <head> 缺少防闪烁偏好读取脚本")
	}
}
