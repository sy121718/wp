package seo

import (
	"encoding/xml"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestWriteSiteFilesGroupedBuildsIndexAndGroups(t *testing.T) {
	dir := t.TempDir()
	base := "https://e.com"
	groups := []SitemapGroup{
		{Name: "pages", Entries: EntriesFromPaths(base, []string{"/", "/about"})},
		{Name: "articles", Entries: EntriesFromPaths(base, []string{"/blog/a"})},
		{Name: "products", Entries: EntriesFromPaths(base, []string{"/p/1"})},
	}
	if err := WriteSiteFilesGrouped(dir, base, groups); err != nil {
		t.Fatalf("WriteSiteFilesGrouped: %v", err)
	}
	var index testSitemapIndex
	if err := xml.Unmarshal([]byte(readSiteFile(t, filepath.Join(dir, SitemapFileName))), &index); err != nil {
		t.Fatalf("sitemap.xml 不是可解析的 sitemapindex: %v", err)
	}
	if len(index.Sitemaps) != 3 {
		t.Fatalf("索引应有 3 组，实际 %d", len(index.Sitemaps))
	}
	want := []string{
		"https://e.com/sitemap-pages.xml",
		"https://e.com/sitemap-articles.xml",
		"https://e.com/sitemap-products.xml",
	}
	for i, loc := range want {
		if index.Sitemaps[i].Loc != loc {
			t.Errorf("索引第 %d 条 loc=%q，期望 %q", i+1, index.Sitemaps[i].Loc, loc)
		}
	}
	var pages testURLSet
	if err := xml.Unmarshal([]byte(readSiteFile(t, filepath.Join(dir, "sitemap-pages.xml"))), &pages); err != nil {
		t.Fatalf("pages 组解析失败: %v", err)
	}
	if len(pages.URLs) != 2 {
		t.Errorf("pages 组应有 2 条，实际 %d", len(pages.URLs))
	}
	if robots := readSiteFile(t, filepath.Join(dir, "robots.txt")); !strings.Contains(robots, "Sitemap: https://e.com/sitemap.xml") {
		t.Errorf("robots 应指向索引: %s", robots)
	}
}

func TestWriteSiteFilesGroupedSkipsEmptyGroup(t *testing.T) {
	dir := t.TempDir()
	base := "https://e.com"
	if err := WriteSiteFilesGrouped(dir, base, []SitemapGroup{
		{Name: "pages", Entries: EntriesFromPaths(base, []string{"/"})},
		{Name: "articles"},
	}); err != nil {
		t.Fatalf("WriteSiteFilesGrouped: %v", err)
	}
	var index testSitemapIndex
	if err := xml.Unmarshal([]byte(readSiteFile(t, filepath.Join(dir, SitemapFileName))), &index); err != nil {
		t.Fatalf("索引解析失败: %v", err)
	}
	if len(index.Sitemaps) != 1 || index.Sitemaps[0].Loc != "https://e.com/sitemap-pages.xml" {
		t.Fatalf("空组不应出现在索引: %+v", index.Sitemaps)
	}
	if _, err := os.Stat(filepath.Join(dir, "sitemap-articles.xml")); !os.IsNotExist(err) {
		t.Fatalf("空组不应写出文件: %v", err)
	}
}

func TestWriteSiteFilesSwitchCleansOldSitemapFiles(t *testing.T) {
	dir := t.TempDir()
	base := "https://e.com"
	entries := EntriesFromPaths(base, []string{"/", "/a"})
	if err := WriteSiteFiles(dir, base, entries); err != nil {
		t.Fatalf("默认模式: %v", err)
	}
	if err := WriteSiteFilesGrouped(dir, base, []SitemapGroup{
		{Name: "pages", Entries: entries},
	}); err != nil {
		t.Fatalf("分组模式: %v", err)
	}
	if err := WriteSiteFiles(dir, base, entries); err != nil {
		t.Fatalf("切回默认: %v", err)
	}
	for _, name := range []string{"sitemap-pages.xml", "sitemap-1.xml"} {
		if _, err := os.Stat(filepath.Join(dir, name)); !os.IsNotExist(err) {
			t.Errorf("旧 sitemap 文件未清理: %s", name)
		}
	}
}

func TestSanitizeSitemapGroupName(t *testing.T) {
	for raw, want := range map[string]string{
		"pages":      "pages",
		" Products ": "products",
		"../etc":     "etc",
		"1page":      "",
		"":           "",
	} {
		if got := sanitizeSitemapGroupName(raw); got != want {
			t.Errorf("sanitizeSitemapGroupName(%q) = %q，期望 %q", raw, got, want)
		}
	}
}
