package seoservice

import (
	"net/url"
	"os"
	"path/filepath"
	"testing"

	"go_wp/pkg/seo"
)

func TestSitemapImageRobotsDecisions(t *testing.T) {
	const base = "https://shop.example"
	dir := t.TempDir()
	if err := seo.WriteSiteFiles(dir, base, []seo.SitemapEntry{{Loc: base + "/post", Images: []string{base + "/storage/photo.jpg"}}}); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(filepath.Join(dir, "robots.txt"))
	if err != nil {
		t.Fatal(err)
	}
	rules := &robotsRules{groups: parseRobotsTxt(string(data))}
	for _, agent := range []string{"Googlebot", "OAI-SearchBot"} {
		for path, want := range map[string]bool{"/post": true, "/storage/photo.jpg": true, "/storage/photo.jpg?x=1": false, "/storage/photo.jpg.bak": false, "/storage/other.jpg": false, "/storage/": false, "/api/private": false, "/admin": false} {
			target, err := url.Parse(base + path)
			if err != nil {
				t.Fatal(err)
			}
			if got := rules.evaluate(agent, target); got.allowed != want {
				t.Errorf("%s %s 决策 %s，期望允许=%t", agent, path, got.String(), want)
			}
		}
	}
}
