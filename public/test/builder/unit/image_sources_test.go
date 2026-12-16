package unit

import (
	"strings"
	"testing"

	htmlparser "golang.org/x/net/html"

	"go_wp/pkg/builder"
	"go_wp/pkg/builder/core"
)

// mustIndex 返回子串首次出现位置，缺失即失败（顺序断言用）。
func mustIndex(t *testing.T, haystack, needle string) int {
	t.Helper()
	i := strings.Index(haystack, needle)
	if i < 0 {
		t.Fatalf("输出缺少 %q\n实际: %s", needle, haystack)
	}
	return i
}

func TestImagePictureThreeEnds(t *testing.T) {
	c, err := compile(t, svgImageDoc(t, `{"src":{"desktop":"/storage/d.jpg","tablet":"/storage/t.jpg","mobile":"/storage/m.jpg"},"alt":"三端图"}`))
	if err != nil {
		t.Fatalf("编译失败: %v", err)
	}
	html := c.HTML

	if !strings.Contains(html, `<picture class="sky-pic">`) {
		t.Fatalf("缺少 picture 容器: %s", html)
	}
	// 窄屏在前：浏览器取第一个匹配的 source，1024 排前面会让手机图永不生效。
	iMobile := mustIndex(t, html, `<source media="(max-width: 767px)"`)
	iTablet := mustIndex(t, html, `<source media="(max-width: 1024px)"`)
	iImg := mustIndex(t, html, `<img src="`)
	if iMobile > iTablet || iTablet > iImg {
		t.Fatalf("source 顺序应为 手机 → 平板 → img，实际偏移 %d/%d/%d: %s", iMobile, iTablet, iImg, html)
	}

	// 每端只有自己的地址，未设置的端不产生任何额外 URL。
	for _, want := range []string{
		`<source media="(max-width: 767px)" srcset="` + testMediaBaseURL + `/m.jpg"`,
		`<source media="(max-width: 1024px)" srcset="` + testMediaBaseURL + `/t.jpg"`,
		`<img src="` + testMediaBaseURL + `/d.jpg"`,
	} {
		if !strings.Contains(html, want) {
			t.Errorf("缺少 %q\n实际: %s", want, html)
		}
	}
	if strings.Count(html, "<picture") != 1 {
		t.Errorf("picture 数量异常: %s", html)
	}
	if strings.Count(html, "<img") != 1 {
		t.Errorf("img 数量异常: %s", html)
	}
	// 有 picture 时 img 不再挂 srcset：候选集不与 source 重叠。
	if strings.Contains(html, `srcset="`+testMediaBaseURL+`/d.jpg"`) {
		t.Errorf("img 不应重复桌面 srcset: %s", html)
	}
	z := htmlparser.NewTokenizer(strings.NewReader(html))
	if z.Next() != htmlparser.StartTagToken {
		t.Fatalf("缺少图片根节点: %s", html)
	}
	root := z.Token()
	classes := map[string]bool{}
	for _, attr := range root.Attr {
		if attr.Key == "class" {
			for _, token := range strings.Fields(attr.Val) {
				classes[token] = true
			}
		}
	}
	for _, want := range []string{"sky-c-sv1", "sky-image"} {
		if !classes[want] {
			t.Errorf("图片根节点缺少类名 token %q: %s", want, html)
		}
	}
	if strings.Count(html, "</picture>") != 1 || !strings.Contains(html, `alt="三端图"></picture>`) {
		t.Errorf("三端 picture 应包含 source/img 并正确闭合: %s", html)
	}
}

func TestImagePictureDesktopOnlyStaysPlain(t *testing.T) {
	c, err := compile(t, svgImageDoc(t, `{"src":{"desktop":"/storage/d.jpg"},"alt":"单图"}`))
	if err != nil {
		t.Fatalf("编译失败: %v", err)
	}
	if strings.Contains(c.HTML, "<picture") {
		t.Errorf("只有桌面图时不应输出 picture: %s", c.HTML)
	}
	if !strings.Contains(c.HTML, `<img src="`+testMediaBaseURL+`/d.jpg"`) {
		t.Errorf("桌面图缺失: %s", c.HTML)
	}
}

// 旧文档：src 是裸字符串，产出与改造前一致的 img。
func TestImageLegacyStringSrcStillRenders(t *testing.T) {
	c, err := compile(t, svgImageDoc(t, `{"src":"/storage/legacy.jpg","alt":"旧图"}`))
	if err != nil {
		t.Fatalf("编译失败: %v", err)
	}
	for _, want := range []string{
		`<img src="` + testMediaBaseURL + `/legacy.jpg"`,
		`alt="旧图"`,
		`loading="lazy"`,
	} {
		if !strings.Contains(c.HTML, want) {
			t.Errorf("旧文档输出缺少 %q: %s", want, c.HTML)
		}
	}
	if strings.Contains(c.HTML, "<picture") {
		t.Errorf("旧文档不应凭空输出 picture: %s", c.HTML)
	}
}

// 灯箱：浮层内同样只按端取图，两处 picture 都只用各自那一张。
func TestImageLightboxKeepsPerDeviceSource(t *testing.T) {
	c, err := compile(t, svgImageDoc(t, `{"src":{"desktop":"/storage/d.jpg","mobile":"/storage/m.jpg"},"clickAction":"lightbox"}`))
	if err != nil {
		t.Fatalf("编译失败: %v", err)
	}
	html := c.HTML
	if strings.Count(html, "<picture") != 2 {
		t.Fatalf("灯箱内外都应带 picture: %s", html)
	}
	if !strings.Contains(html, `<img src="`+testMediaBaseURL+`/d.jpg" alt="" loading="lazy"`) {
		t.Errorf("灯箱浮层缺 img 兜底: %s", html)
	}
	if n := strings.Count(html, `(max-width: 767px)`); n != 2 {
		t.Errorf("灯箱内外都应带手机 source，实际 %d 处: %s", n, html)
	}
}

// 变体探测分端：桌面变体进桌面 source，平板变体进平板 source，互不串台。
func TestImagePerDeviceSrcsetProbe(t *testing.T) {
	probe := func(u string) []core.AssetVariant {
		switch u {
		case testMediaBaseURL + "/d.jpg":
			return []core.AssetVariant{{URL: testMediaBaseURL + "/d-800.jpg", Width: 800}}
		case testMediaBaseURL + "/t.jpg":
			return []core.AssetVariant{{URL: testMediaBaseURL + "/t-600.jpg", Width: 600}}
		}
		return nil
	}
	c, err := compile(t, svgImageDoc(t, `{"src":{"desktop":"/storage/d.jpg","tablet":"/storage/t.jpg","mobile":"/storage/m.jpg"}}`), builder.WithAssetProbe(probe))
	if err != nil {
		t.Fatalf("编译失败: %v", err)
	}
	html := c.HTML
	for _, want := range []string{
		`<source media="(min-width: 1025px)" srcset="` + testMediaBaseURL + `/d-800.jpg 800w"`,
		`<source media="(max-width: 1024px)" srcset="` + testMediaBaseURL + `/t-600.jpg 600w"`,
		" sizes=",
	} {
		if !strings.Contains(html, want) {
			t.Errorf("缺少 %q\n实际: %s", want, html)
		}
	}
	if strings.Contains(html, `/m.jpg 800w`) || strings.Contains(html, `/t-600.jpg 600w"`+" >") {
		t.Errorf("变体串台: %s", html)
	}
	// 手机端没有变体：source 仍指向裸 URL，不加 descriptors。
	if !strings.Contains(html, `<source media="(max-width: 767px)" srcset="`+testMediaBaseURL+`/m.jpg"`) {
		t.Errorf("手机 source 应退化为裸 URL: %s", html)
	}
}
