package seo

import (
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestRobotsOnlyListsPublishedStorageImages(t *testing.T) {
	dir := t.TempDir()
	const base = "https://shop.example"
	images := []string{base + "/storage/a.jpg", base + "/storage/sub/hero_2-X.WEBP", "https://SHOP.EXAMPLE/storage/a.jpg",
		"http://shop.example/storage/http.jpg", "https://shop.example:9999/storage/port.jpg", "https://alt.example/storage/outer.jpg", "https://user@shop.example/storage/cred.jpg"}
	for _, bad := range []string{"a.pdf", "bad/../x.jpg", "x//a.jpg", "a.jpg?token=secret", "a.jpg?", "*.jpg", "$x.png", "secret%2Fq.png", "%2e%2e/hi.jpeg", "x%0AAllow.jpg", ".x.jpg", "p.svg"} {
		images = append(images, base+"/storage/"+bad)
	}
	page := SitemapEntry{Loc: base + "/one", Images: images}
	skipped := SitemapEntry{Loc: page.Loc, Images: []string{base + "/storage/skipped.png"}}
	groups := []SitemapGroup{{Name: "pages", Entries: []SitemapEntry{page, skipped}}, {Name: "articles", Entries: []SitemapEntry{{Loc: base + "/two", Images: []string{base + "/storage/a.jpg"}}}}, {Name: "articles", Entries: []SitemapEntry{skipped}}}
	plain := BuildRobots(base, "")
	for i := 0; i < 2; i++ {
		if err := WriteSiteFilesGrouped(dir, base, groups); err != nil {
			t.Fatal(err)
		}
		robots := readSiteFile(t, filepath.Join(dir, "robots.txt"))
		want := strings.Replace(plain, "\nSitemap:", "Allow: /storage/a.jpg$\nAllow: /storage/sub/hero_2-X.WEBP$\n\nSitemap:", 1)
		if robots != want {
			t.Fatalf("规则与实际地图图片不符: %q", robots)
		}
		slices.Reverse(images)
	}
	if err := WriteSiteFiles(dir, base, nil); err != nil {
		t.Fatal(err)
	}
	if got := readSiteFile(t, filepath.Join(dir, "robots.txt")); got != plain {
		t.Fatalf("下线后残留放行规则: %s", got)
	}
}

func TestRobotsHonorsImageLimitAndBudget(t *testing.T) {
	const base = "https://shop.example"
	dir := t.TempDir()
	images := make([]string, SitemapImageLimit+1)
	for i := range images {
		images[i] = fmt.Sprintf("%s/storage/%04d.jpg", base, i)
	}
	entry := SitemapEntry{Loc: base + "/p", Images: images}
	write := func() {
		t.Helper()
		if err := WriteSiteFiles(dir, base, []SitemapEntry{entry}); err != nil {
			t.Fatal(err)
		}
	}
	write()
	raw := readSiteFile(t, filepath.Join(dir, "robots.txt"))
	if strings.Count(raw, "Allow: /storage/") != SitemapImageLimit || strings.Contains(raw, "/1000.jpg") {
		t.Fatal("单页图片截断与 robots 不一致")
	}
	for i := range images {
		images[i] = fmt.Sprintf("%s/storage/%s/%04d.jpg", base, strings.Repeat("long/", 108), i)
	}
	write()
	raw = readSiteFile(t, filepath.Join(dir, "robots.txt"))
	if len(raw) > 500*1024 || !strings.Contains(raw, "Disallow: /storage/") || !strings.Contains(raw, "Sitemap: "+base+"/sitemap.xml\n") || strings.Contains(raw, "Allow: /storage/") {
		t.Fatal("超过预算时未保留保守策略")
	}
}
