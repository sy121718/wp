package pubservice

import (
	"slices"
	"strings"
	"testing"

	pubmodel "go_wp/internal/module/publication/model"
	"go_wp/pkg/seo"
)

func TestSitemapImagesReadActivePagesAndPresentations(t *testing.T) {
	dir := t.TempDir()
	writeActiveArtifact(t, dir, "/page", `<html><head><title>Page</title></head><body><img src="/images/a.jpg"><img src="/images/a.jpg#preview"><img src="https://cdn.example/b.jpg?a=1&amp;b=2"><img src="data:image/png;base64,AA"><img src="https://user:pass@example.com/private.jpg"><template><img src="/inert.jpg"></template></body></html>`)
	writeActiveArtifact(t, dir, "/products/item", `<html><head><title>Product</title></head><body><img src="photo.webp"><img src="//cdn.example/product.webp"></body></html>`)
	routes := []pubmodel.RouteEntity{
		{Path: "/page", PageID: testStrPtr("page")},
		{Path: "/products/item", PresentationID: testStrPtr("presentation")},
	}
	entries := sitemapEntriesWithRoutes("https://example.com", routes, nil, "", "off")
	got, err := sitemapEntriesFromActiveHTML(true, dir, "https://example.com", entries)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := seo.BuildSitemap(got)
	if err != nil {
		t.Fatal(err)
	}
	for _, image := range []string{"https://example.com/images/a.jpg", "https://cdn.example/b.jpg?a=1&amp;b=2", "https://example.com/products/photo.webp", "https://cdn.example/product.webp"} {
		if !strings.Contains(raw, image) {
			t.Fatalf("缺已激活图片 %s: %s", image, raw)
		}
	}
	for _, forbidden := range []string{"#preview", "data:image", "user:pass", "inert.jpg"} {
		if strings.Contains(raw, forbidden) {
			t.Fatalf("不得收录 %q: %s", forbidden, raw)
		}
	}
	if strings.Count(raw, "<image:loc>https://example.com/images/a.jpg</image:loc>") != 1 {
		t.Fatalf("重复图片没有去重: %s", raw)
	}
	// 下线后即使磁盘仍有旧产物，也只消费仍然激活的路由集合。
	got, err = sitemapEntriesFromActiveHTML(true, dir, "https://example.com", entries[:1])
	if err != nil || len(got) != 1 || got[0].Loc != "https://example.com/page" {
		t.Fatalf("下线展示实例仍被收录: %+v %v", got, err)
	}
}

func TestSitemapImagesNoindexFiltersAlternates(t *testing.T) {
	dir := t.TempDir()
	writeActiveArtifact(t, dir, "/about", `<html><head><title>About</title></head><body><img src="a.jpg"></body></html>`)
	writeActiveArtifact(t, dir, "/en/about", `<html><head><title>About</title><meta name="ROBOTS" content="NoIndex, follow"></head><body><img src="secret.jpg"></body></html>`)
	routes := []pubmodel.RouteEntity{{Path: "/about", PageID: testStrPtr("page")}, {Path: "/en/about", PageID: testStrPtr("page")}}
	entries := sitemapEntriesWithRoutes("https://example.com", routes, []string{"zh-CN", "en-US"}, "zh-CN", "default_plain")
	got, err := sitemapEntriesFromActiveHTML(true, dir, "https://example.com", entries)
	if err != nil || len(got) != 1 {
		t.Fatalf("noindex 过滤不符: %+v %v", got, err)
	}
	raw, err := seo.BuildSitemap(got)
	if err != nil || strings.Contains(raw, "/en/about") || strings.Contains(raw, "secret.jpg") || strings.Contains(raw, "xhtml:link") {
		t.Fatalf("noindex 或已退化单语种的 alternate 被保留: %s %v", raw, err)
	}
	for _, value := range []string{"none", "noindex", "noindex, index"} {
		media, err := sitemapHTMLFacts(true, strings.NewReader(`<html><head><meta name="googlebot" content="`+value+`"></head></html>`), "https://example.com/")
		if err != nil || !media.noindex {
			t.Fatalf("Googlebot noindex 未识别: %q %v", value, err)
		}
	}
}

func TestSitemapImagesBaseURLAndSiteIsolation(t *testing.T) {
	media, err := sitemapHTMLFacts(true, strings.NewReader(`<html><head><base href="/media/"><base href="https://wrong.example/"></head><body><img src="photo.jpg"></body></html>`), "https://a.example/products/item")
	if err != nil || !slices.Equal(media.images, []string{"https://a.example/media/photo.jpg"}) {
		t.Fatalf("首个 base 地址解析不符: %v %v", media.images, err)
	}
	for _, host := range []string{"a.example", "b.example"} {
		dir := t.TempDir()
		writeActiveArtifact(t, dir, "/", `<html><head><title>Site</title></head><body><img src="/`+host+`.jpg"></body></html>`)
		base := "https://" + host
		entries, err := sitemapEntriesFromActiveHTML(true, dir, base, []seo.SitemapEntry{seo.EntryForPath(base, "/")})
		if err != nil || len(entries) != 1 || !slices.Equal(entries[0].Images, []string{base + "/" + host + ".jpg"}) {
			t.Fatalf("站点图片混入其他发布空间: %+v %v", entries, err)
		}
	}
}

func TestSitemapImagesMissingArtifactFails(t *testing.T) {
	dir := t.TempDir()
	if _, err := sitemapEntriesFromActiveHTML(true, dir, "https://example.com", []seo.SitemapEntry{seo.EntryForPath("https://example.com", "/missing")}); err == nil {
		t.Fatal("缺失激活产物必须返回错误")
	}
}

func TestSitemapImagesWithoutConfiguredDomain(t *testing.T) {
	dir := t.TempDir()
	writeActiveArtifact(t, dir, "/page", `<html><head><title>Page</title></head><body><img src="/relative.jpg"><img src="https://cdn.example/absolute.jpg"></body></html>`)
	writeActiveArtifact(t, dir, "/hidden", `<html><head><meta name="robots" content="noindex"></head></html>`)
	entries, err := sitemapEntriesFromActiveHTML(true, dir, "", []seo.SitemapEntry{seo.EntryForPath("", "/page"), seo.EntryForPath("", "/hidden")})
	if err != nil || len(entries) != 1 || entries[0].Loc != "/page" || !slices.Equal(entries[0].Images, []string{"https://cdn.example/absolute.jpg"}) {
		t.Fatalf("未配置域名时不得虚构相对图片域名或跳过 noindex: %+v %v", entries, err)
	}
}

func TestSitemapNoMediaKeepsRobotsAndAlternates(t *testing.T) {
	if _, err := sitemapHTMLFacts(false, strings.NewReader("<head></head>"), "https://alice@example.com/"); err == nil {
		t.Fatal("关闭媒体地图不得放宽页面 URL 校验")
	}
	dir := t.TempDir()
	const host = "https://example.com"
	writeActiveArtifact(t, dir, "/hidden", `<head><meta name="Googlebot" content="Follow;NONE"></head><body></body>`)
	writeActiveArtifact(t, dir, "/visible", `<head><script>let hidden='<meta name="robots" content="noindex">'</script><template><meta name="robots" content="none"></template></head><body><img src="/secret.jpg"><video src="/clip.mp4"></video></body>`)
	visible := seo.EntryForPath(host, "/visible")
	hidden := seo.EntryForPath(host, "/hidden")
	visible.Alternates = []seo.SitemapAlternate{{Href: visible.Loc}, {Href: hidden.Loc}}
	entries, err := sitemapEntriesFromActiveHTML(false, dir, host, []seo.SitemapEntry{hidden, visible})
	if err != nil || len(entries) != 1 || entries[0].Loc != visible.Loc || len(entries[0].Alternates) != 1 || entries[0].Alternates[0].Href != visible.Loc || len(entries[0].Images)+len(entries[0].Videos) != 0 {
		t.Fatalf("基础地图索引过滤异常 %#v %v", entries, err)
	}
	body := strings.NewReader("<html><head></head><body>" + strings.Repeat("x", 65536) + "</body>")
	if _, err := sitemapIndexing(body); err != nil || body.Len() < 60000 {
		t.Fatalf("基础地图不应扫描正文 %v", err)
	}
}
