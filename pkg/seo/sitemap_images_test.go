package seo

import (
	"encoding/xml"
	"fmt"
	"slices"
	"strings"
	"testing"
)

func TestSitemapImagesXMLDeterministicAndEscaped(t *testing.T) {
	images := []string{"https://cdn.example/a?a=1&b=2", "https://cdn.example/z.jpg", " https://cdn.example/z.jpg ", ""}
	entry := SitemapEntry{Loc: "https://example.com/item", Images: images}
	first, err := BuildSitemap([]SitemapEntry{entry})
	if err != nil {
		t.Fatal(err)
	}
	slices.Reverse(images)
	second, err := BuildSitemap([]SitemapEntry{entry})
	if err != nil || first != second {
		t.Fatalf("图片输入顺序不得影响 Sitemap 字节: %v", err)
	}
	if !strings.Contains(first, `xmlns:image="`+imageNamespace+`"`) || !strings.Contains(first, "a=1&amp;b=2") {
		t.Fatalf("缺图片命名空间或 XML 转义: %s", first)
	}
	var set struct {
		URLs []struct {
			Images []struct {
				Loc string `xml:"http://www.google.com/schemas/sitemap-image/1.1 loc"`
			} `xml:"http://www.google.com/schemas/sitemap-image/1.1 image"`
		} `xml:"url"`
	}
	if err := xml.Unmarshal([]byte(first), &set); err != nil {
		t.Fatal(err)
	}
	if len(set.URLs) != 1 || len(set.URLs[0].Images) != 2 || set.URLs[0].Images[0].Loc != "https://cdn.example/a?a=1&b=2" {
		t.Fatalf("解析后的图片条目不符: %+v", set)
	}
}

func TestSitemapImagesLimit(t *testing.T) {
	images := make([]string, SitemapImageLimit+5)
	for i := range images {
		images[i] = fmt.Sprintf("https://example.com/%04d.jpg", i)
	}
	got := normalizeSitemapImages(images)
	if len(got) != SitemapImageLimit || got[0] != images[0] || got[len(got)-1] != images[SitemapImageLimit-1] {
		t.Fatalf("图片上限或确定性顺序不符: %d", len(got))
	}
	raw, err := BuildSitemap([]SitemapEntry{{Loc: "https://example.com/"}})
	if err != nil || strings.Contains(raw, "xmlns:image") || strings.Contains(raw, "image:image") {
		t.Fatalf("无图片页面不应增加图片 XML: %v %s", err, raw)
	}
}
