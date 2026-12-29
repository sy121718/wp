package pubservice_test

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	pubservice "go_wp/internal/module/publication/service"
	"go_wp/pkg/publish"
	"go_wp/pkg/seo"
	"go_wp/public/test/support"
)

func TestRefreshSiteFilesRemovesNowGuardedPages(t *testing.T) {
	t.Setenv("GO_WP_SEO_FEED", "on")
	db := support.NewMigratedPGTestDB(t)
	project, site, _ := seedDualSiteRoutes(t, db)
	dir, err := publish.SpaceRoot(t.TempDir(), site)
	if err != nil {
		t.Fatal(err)
	}
	svc := pubservice.NewService(db)
	svc.Link(pubservice.PublicationLinkDeps{PagePathKinds: pageKindsStub{"/": "home", "/only-a": "article"}})
	writeSitemapActiveHTML(t, dir, "/", `<html><head><title>隐藏首页</title></head></html>`)
	writeSitemapActiveHTML(t, dir, "/only-a", `<html><head><title>隐藏文章</title><script type="application/ld+json">{"@type":"Article"}</script></head></html>`)
	refresh := func() error {
		return svc.RefreshSiteFiles(context.Background(), project, "https://a.example", dir, nil, "", "off", "split", "")
	}
	read := func(name string) string {
		t.Helper()
		b, e := os.ReadFile(filepath.Join(dir, name))
		if e != nil {
			t.Fatal(e)
		}
		return string(b)
	}
	if err := refresh(); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(read("sitemap-articles.xml"), "/only-a") || !strings.Contains(read(seo.FeedFileName), "隐藏文章") {
		t.Fatal("初始公开产物未收录")
	}
	for rel, raw := range map[string]string{"index": `{"type":"member"}`, "only-a": `{`} {
		if err := os.WriteFile(filepath.Join(dir, rel, publish.GuardMetaFileName), []byte(raw), 0600); err != nil {
			t.Fatal(err)
		}
	}
	if err := refresh(); err == nil || !strings.Contains(err.Error(), "only-a") {
		t.Fatalf("守卫损坏时应报告对应页面: %v", err)
	}
	if len(readSitemapLocs(t, dir)) != 0 || strings.Contains(read(seo.FeedFileName), "隐藏") || strings.Contains(read(seo.FeedFileName), "/only-a") {
		t.Fatal("整站刷新后仍保留受保护内容")
	}
	for _, name := range []string{"sitemap-articles.xml", "sitemap-pages.xml"} {
		if _, err := os.Stat(filepath.Join(dir, name)); !os.IsNotExist(err) {
			t.Fatalf("旧分片未清理 %s: %v", name, err)
		}
	}
}
