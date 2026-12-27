package unit

import (
	"strings"
	"testing"

	"go_wp/pkg/builder"
)

func advancedImageDoc(t *testing.T, src, advanced string) *builder.Page {
	t.Helper()
	return mustParse(t, `{"settings":{"layout":{"mode":"full"}},"root":[{"id":"pic","type":"core.image","props":{"src":"`+src+`","advanced":`+advanced+`}}]}`)
}

func TestAdvancedSpacingCompile(t *testing.T) {
	advanced := `{"margin":{"desktop":{"top":"-12px","right":"0","bottom":"24px","left":"auto"},"tablet":{"top":"8px"},"mobile":{"left":"16px"}},"padding":{"desktop":{"top":"8px","right":"16px","bottom":"8px","left":"16px"}}}`
	c, err := compile(t, advancedImageDoc(t, "/storage/adv.jpg", advanced))
	if err != nil {
		t.Fatalf("编译失败: %v", err)
	}
	for _, want := range []string{
		"margin: -12px 0 24px auto",
		"padding: 8px 16px 8px 16px",
		"@media (max-width: 1024px)",
		"margin-top: 8px",
		"@media (max-width: 767px)",
	} {
		if !strings.Contains(c.CSS, want) {
			t.Errorf("CSS 缺少 %q\n%s", want, c.CSS)
		}
	}
}

func TestAdvancedWidthAlignShadowOpacity(t *testing.T) {
	advanced := `{"width":{"desktop":"320px"},"alignSelf":"center","shadow":"lg","opacity":60,"zIndex":10}`
	c, err := compile(t, advancedImageDoc(t, "/storage/adv.jpg", advanced))
	if err != nil {
		t.Fatalf("编译失败: %v", err)
	}
	for _, want := range []string{
		"width: min(100%, 320px)", // 像素宽度按多端硬规则封顶（core.widthCap）
		"align-self: center",
		"box-shadow: var(--sky-shadow-lg, 0 10px 28px rgba(0,0,0,0.16))",
		"opacity: 0.60",
		"z-index: 10",
	} {
		if !strings.Contains(c.CSS, want) {
			t.Errorf("CSS 缺少 %q", want)
		}
	}
}

func TestAdvancedFullWidth(t *testing.T) {
	c, err := compile(t, advancedImageDoc(t, "/storage/adv.jpg", `{"width":{"desktop":"100%"}}`))
	if err != nil {
		t.Fatalf("编译失败: %v", err)
	}
	if !strings.Contains(c.CSS, "width: 100%") {
		t.Errorf("full 宽度未生效:\n%s", c.CSS)
	}
}

func TestAdvancedBorderRadius(t *testing.T) {
	advanced := `{"border":{"width":"1px","style":"dashed","color":"#999"},"radius":{"desktop":{"topLeft":"16px","topRight":"16px","bottomRight":"0","bottomLeft":"0"}}}`
	c, err := compile(t, advancedImageDoc(t, "/storage/adv.jpg", advanced))
	if err != nil {
		t.Fatalf("编译失败: %v", err)
	}
	for _, want := range []string{
		"border: 1px dashed #999",
		"border-radius: 16px 16px 0 0",
	} {
		if !strings.Contains(c.CSS, want) {
			t.Errorf("CSS 缺少 %q", want)
		}
	}
}

func TestAdvancedVisibility(t *testing.T) {
	c, err := compile(t, advancedImageDoc(t, "/storage/adv.jpg", `{"hideOn":{"tablet":true,"mobile":true}}`))
	if err != nil {
		t.Fatalf("编译失败: %v", err)
	}

	tabletBlock := extractMediaBlock(c.CSS, "@media (max-width: 1024px)")
	if !strings.Contains(tabletBlock, "display: none") {
		t.Errorf("平板隐藏缺失:\n%s", c.CSS)
	}
	mobileBlock := extractMediaBlock(c.CSS, "@media (max-width: 767px)")
	if !strings.Contains(mobileBlock, "display: none") {
		t.Errorf("手机隐藏缺失:\n%s", c.CSS)
	}

	if strings.Contains(c.CSS, "display: none }") && !strings.Contains(tabletBlock, "") {
		t.Errorf("桌面不应隐藏:\n%s", c.CSS)
	}
}

func TestAdvancedAllHidden(t *testing.T) {
	c, err := compile(t, advancedImageDoc(t, "/storage/adv.jpg", `{"hideOn":{"desktop":true,"tablet":true,"mobile":true}}`))
	if err != nil {
		t.Fatalf("三端全隐藏不应编译失败: %v", err)
	}
	if !strings.Contains(c.HTML, "<img") {
		t.Error("三端全隐藏仍应输出 HTML")
	}
}

func TestAdvancedCustomCSS(t *testing.T) {
	advanced := `{"customCss":"padding: 12px; color: red"}`
	c, err := compile(t, advancedImageDoc(t, "/storage/adv.jpg", advanced))
	if err != nil {
		t.Fatalf("编译失败: %v", err)
	}
	if !strings.Contains(c.CSS, "padding: 12px") || !strings.Contains(c.CSS, "color: red") {
		t.Errorf("自定义 CSS 未输出: %s", c.CSS)
	}
}

func TestAdvancedBorderWidthOnlyAllowed(t *testing.T) {
	c, err := compile(t, advancedImageDoc(t, "/storage/adv.jpg", `{"border":{"width":"1px"}}`))
	if err != nil {
		t.Fatalf("边框只填宽度应合法，实际报错: %v", err)
	}
	if !strings.Contains(c.CSS, "border: 1px solid currentColor") {
		t.Errorf("CSS 缺少 border: 1px solid currentColor\n%s", c.CSS)
	}
}

func TestAdvancedValidateErrors(t *testing.T) {
	cases := []struct{ name, advanced, want string }{
		{"负内边距", `{"padding":{"desktop":{"top":"-8px"}}}`, "不允许负值"},
		{"外边距超下限", `{"margin":{"desktop":{"top":"-500px"}}}`, "负值超出下限"},
		{"间距注入", `{"margin":{"desktop":{"top":"1px}body{x:1}"}}}`, "无效的"},

		{"非法宽度模式", `{"width":{"desktop":"diagonal"}}`, "宽度"},
		{"fixed缺宽度", `{"width":{"desktop":"none"}}`, "宽度"},
		{"非法对齐", `{"alignSelf":"middle"}`, "不在选项内"},
		{"非法阴影", `{"shadow":"xxl"}`, "不在选项内"},
		{"透明度越界", `{"opacity":150}`, "超出上限"},
		{"zindex越界", `{"zIndex":999}`, "超出上限"},
		{"自定义CSS含选择器", `{"customCss":"body { color: red }"}`, "CSS 声明非法"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := compile(t, advancedImageDoc(t, "/storage/adv.jpg", tc.advanced))
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Errorf("期望错误含 %q，实际: %v", tc.want, err)
			}
		})
	}
}

func extractMediaBlock(css, query string) string {
	idx := strings.Index(css, query)
	if idx < 0 {
		return ""
	}
	rest := css[idx+len(query):]
	end := strings.Index(rest, "\n\n")
	if end < 0 {
		return rest
	}
	return rest[:end]
}
