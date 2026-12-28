package seo

import (
	"encoding/xml"
	"slices"
	"strings"
	"testing"
)

func TestSitemapVideoNamespaceEscapingAndDeduplication(t *testing.T) {
	const page = "https://site.example/item"
	v := SitemapVideo{Title: "开箱 & 演示", Description: strings.Repeat("影", 2050), Thumbnail: "https://cdn.example/thumb.jpg", ContentURL: "https://cdn.example/test.mp4?a=1&b=2", PlayerURL: "https://player.example/demo"}
	justPlayer, justFile := v, v
	justPlayer.ContentURL = ""
	justFile.PlayerURL = ""
	e := SitemapEntry{Loc: page, Videos: []SitemapVideo{v, justPlayer, justFile, v}}
	first, err := BuildSitemap([]SitemapEntry{e})
	if err != nil {
		t.Fatal(err)
	}
	slices.Reverse(e.Videos)
	second, err := BuildSitemap([]SitemapEntry{e})
	if err != nil || first != second || strings.Count(first, "<video:video>") != 1 || !strings.Contains(first, "a=1&amp;b=2") {
		t.Fatalf("排序、去重或转义有误 %v %s", err, first)
	}
	var parsed struct {
		URLs []struct {
			Videos []struct {
				Title   string `xml:"http://www.google.com/schemas/sitemap-video/1.1 title"`
				Desc    string `xml:"http://www.google.com/schemas/sitemap-video/1.1 description"`
				Player  string `xml:"http://www.google.com/schemas/sitemap-video/1.1 player_loc"`
				Content string `xml:"http://www.google.com/schemas/sitemap-video/1.1 content_loc"`
			} `xml:"http://www.google.com/schemas/sitemap-video/1.1 video"`
		} `xml:"url"`
	}
	if err := xml.Unmarshal([]byte(first), &parsed); err != nil || len(parsed.URLs) != 1 || len(parsed.URLs[0].Videos) != 1 {
		t.Fatalf("视频命名空间错误 %v", err)
	}
	got := parsed.URLs[0].Videos[0]
	if got.Title != v.Title || got.Content != v.ContentURL || got.Player != v.PlayerURL || got.Desc != strings.Repeat("影", 2048) {
		t.Fatalf("XML 反序列化与原记录不符 %+v", got)
	}
}

func TestSitemapGroupedMediaRemovedWhenUnpublished(t *testing.T) {
	dir := t.TempDir()
	const base = "https://site.example"
	v := SitemapVideo{Title: "演示", Description: "版本一", Thumbnail: base + "/preview.png", ContentURL: base + "/1.mp4"}
	groups := []SitemapGroup{{Name: "products", Entries: []SitemapEntry{{Loc: base + "/item", Videos: []SitemapVideo{v}}}}, {Name: "pages", Entries: []SitemapEntry{{Loc: base + "/"}}}}
	if err := WriteSiteFilesGrouped(dir, base, groups); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(readSiteFile(t, dir+"/sitemap-products.xml"), v.ContentURL) || strings.Contains(readSiteFile(t, dir+"/sitemap-pages.xml"), "xmlns:video") {
		t.Fatal("视频跨组或遗失")
	}
	if err := WriteSiteFilesGrouped(dir, base, groups[1:]); err != nil {
		t.Fatal(err)
	}
	if files := listShardFiles(t, dir); !slices.Equal(files, []string{"sitemap-pages.xml"}) {
		t.Fatalf("下线后仍有旧分组 %v", files)
	}
}

func TestMediaHeavyEntriesSplitBeforeCountLimit(t *testing.T) {
	// 引号需转义，同一个长描述在多页复用。
	video := SitemapVideo{Title: "演示", Description: strings.Repeat(`"`, 2048), Thumbnail: "https://example.com/thumb.jpg", ContentURL: "https://example.com/clip.mp4"}
	entries := EntriesFromPaths("https://example.com", shardPaths(6000))
	for i := range entries {
		entries[i].Videos = []SitemapVideo{video}
	}
	shards := ShardEntries(entries)
	if len(shards) < 2 {
		t.Fatal("视频密集时应在 URL 数量上限前分片")
	}
	count := 0
	for _, shard := range shards {
		size := 0
		for _, e := range shard {
			size += sitemapEntryBudget(e)
		}
		if size > sitemapMaxBytes {
			t.Fatalf("超出字节上限 %d", size)
		}
		count += len(shard)
	}
	if count != len(entries) {
		t.Fatalf("分片丢失条目 %d/%d", count, len(entries))
	}
}
