package compliance

import (
	"strings"
	"testing"
)

func TestGEOExtractableContent(t *testing.T) {
	check := func(raw string, expected ...string) {
		t.Helper()
		score, issues, err := InspectGEO([]byte(raw))
		if err != nil || score < 0 || score > 100 || len(issues) != len(expected) || (score == 100) != (len(expected) == 0) {
			t.Fatalf("检测结果 %d %+v %v，预期 %v", score, issues, err, expected)
		}
		for i, want := range expected {
			if got := issues[i].Kind + "@" + issues[i].NodeID; got != want {
				t.Fatalf("第 %d 项为 %s，预期 %s", i, got, want)
			}
		}
	}
	const body = `<main><h1>键盘手册</h1><p>连接 USB 接收器后，按下配对键三秒，指示灯将开始闪烁。</p><a href="/related">相关文档</a></main>`
	check(body)
	check(`<script type="application/ld+json">null</script>`+body, "geo-markup@")
	check(`<script type="application/ld+json">[{"@type":"Product","sku":"kb"},{"@type":"Product","offers":{"price":12,"availability":"InStock","priceCurrency":"CNY"}}]</script>`+body, "geo-product@")
	check(`<meta name="googlebot" content="max-snippet:0"><a class="sky-skip-link" href="#main-content">跳转正文</a><nav><a href="/news">新闻</a></nav><main class="sky-c-empty"><h1> </h1><template><p>内容</p></template><p hidden>内容</p><div aria-hidden="true">内容</div><p style="display: none">内容</p><script>隐藏内容</script></main>`,
		"geo-index@", "geo-entity@empty", "geo-text@empty", "geo-facts@empty", "geo-links@empty")
	check(`<meta name="robots" content="noindex, follow"><meta name="robots" content="index">`+body, "geo-index@")
	check(strings.Replace(body, "/related", "//external.example/path", 1), "geo-links@")
	check(`<link rel="canonical" href="https://site.test/a">`+strings.Replace(body, "/related", "https://site.test/a#spec", 1), "geo-links@")
	check(`<link rel="canonical" href="https://site.test/a">` + strings.Replace(body, "/related", "https://site.test/help", 1))
	check(strings.Replace(body, "</main>", `<h1 class="sky-c-second">另一个主题</h1></main>`, 1), "geo-entity@second")
	check(strings.Replace(body, "</p>", `</p><p class="sky-c-copy">连接 USB 接收器后，按下配对键三秒，指示灯将开始闪烁。</p>`, 1), "geo-text@copy")
	check(`<script type="application/ld+json">{</script>`+body, "geo-markup@")
	check(`<script type="application/ld+json">{"@graph":[{"@type":"Organization","name":"公司"},{"@type":"Article","headline":"键盘手册"}]}</script>`+body, "geo-source@")
	check(`<script type="application/ld+json">{"@type":"Article","headline":"键盘手册","author":{"name":"张三"},"datePublished":"2026-01-01"}</script>` + body)
	check(`<script type="application/ld+json">{"@type":"Product","name":"别的商品"}</script>`+body, "geo-markup@", "geo-product@")
	check(`<script type="application/ld+json">{"@type":"Product","name":"键盘手册","sku":"kb","offers":[{"price":0,"priceCurrency":"CNY","availability":"InStock"}]}</script>` + body)
}
