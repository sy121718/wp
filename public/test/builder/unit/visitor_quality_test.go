package unit

import (
	"strings"
	"testing"

	xhtml "golang.org/x/net/html"

	"go_wp/pkg/builder"
	"go_wp/pkg/seo/compliance"
)

// 访客、搜索引擎和预览复用同一份页面输入。图片仅在离线解析时加入，浏览器不请求外站。
func visitorGuide(t *testing.T, mode builder.CompileMode, image bool) string {
	t.Helper()
	media := ""
	if image {
		media = `,{"id":"photo","type":"core.image","props":{"src":"/storage/hero.jpg","alt":"苏州仓的收货区"}}`
	}
	p := mustParse(t, `{"settings":{"layout":{"mode":"full"},"seo":{"title":"仓库收货指南","description":"了解入库与验收步骤","canonical":"/guide"}},"root":[
		{"id":"title","type":"core.heading","props":{"tag":"h1","text":"仓库收货指南"}},
		{"id":"steps","type":"core.tabs","props":{"navStyle":"segmented","activeColor":"#999999","tabs":[{"label":"验收"},{"label":"入库"}]},"children":[
			{"id":"first","type":"core.heading","props":{"tag":"h2","text":"核对到货数量"}},
			{"id":"next","type":"core.heading","props":{"tag":"h2","text":"登记入库记录"}}]},
		{"id":"more","type":"core.button","props":{"text":"查看仓库地址","action":"internal","value":"/warehouse"}}`+media+`]}`)
	c, err := compile(t, p, builder.WithCompileMode(mode), builder.WithCurrentPath("/guide"), builder.WithLanguage("zh-CN"))
	if err != nil {
		t.Fatal(err)
	}
	html, err := builder.RenderDocument(c)
	if err != nil {
		t.Fatal(err)
	}
	return html
}

// Google 搜索要素：针对明确需要收录的页面检查原始 HTML，不借助脚本补全链接或正文。
func TestVisitorGuideSearchEssentials(t *testing.T) {
	html := visitorGuide(t, builder.CompileModePublish, true)
	report := compliance.Inspect(compliance.Artifact{URL: "/guide", Lang: "zh-CN", HTML: []byte(html), SitemapListed: true})
	if !report.OK() || !report.Index.Index || !report.Index.Follow {
		t.Fatalf("公开指南的索引策略或 head 异常：%+v", report)
	}
	doc, err := xhtml.Parse(strings.NewReader(html))
	if err != nil {
		t.Fatal(err)
	}
	var title, heading, body, link, image bool
	for n := range doc.Descendants() {
		if n.Type != xhtml.ElementNode {
			continue
		}
		switch n.Data {
		case "title":
			title = strings.Contains(textOf(n), "仓库收货指南")
		case "h1":
			heading = heading || strings.Contains(textOf(n), "仓库收货指南")
		case "h2":
			body = body || strings.Contains(textOf(n), "核对到货数量")
		case "a":
			link = link || attr(n, "href") == "/warehouse" && strings.TrimSpace(textOf(n)) == "查看仓库地址"
		case "img":
			image = image || strings.HasSuffix(attr(n, "src"), "/hero.jpg") && attr(n, "alt") == "苏州仓的收货区"
		}
	}
	if !title || !heading || !body || !link || !image {
		t.Fatalf("访客 HTML 丢失搜索信息：标题=%t 主标题=%t 正文=%t 可抓取链接=%t 信息图替代文本=%t", title, heading, body, link, image)
	}
}
