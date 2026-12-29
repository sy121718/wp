package pubservice

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	pubmodel "go_wp/internal/module/publication/model"
	"go_wp/pkg/publish"
	"go_wp/pkg/seo"
)

// 单独检测地图组装时也要核验延迟到整站写出后上报的守卫错误。
func sitemapEntriesFromActiveHTML(withMedia bool, dir, baseURL string, entries []seo.SitemapEntry) ([]seo.SitemapEntry, error) {
	var access siteFileAccess
	out, err := access.sitemapEntriesFromActiveHTML(withMedia, dir, baseURL, entries)
	return out, access.result(err)
}

func writeSiteFileGuard(t *testing.T, dir, path, guard string) {
	t.Helper()
	file, ok := activeHTMLFile(dir, path)
	if !ok {
		t.Fatalf("缺少 %s 产物", path)
	}
	if err := os.WriteFile(filepath.Join(filepath.Dir(file), publish.GuardMetaFileName), []byte(guard), 0600); err != nil {
		t.Fatal(err)
	}
}

func TestSitemapGuardedAlternatesAndMedia(t *testing.T) {
	dir := t.TempDir()
	const base = "https://site.test"
	writeActiveArtifact(t, dir, "/live", `<img src="/live.jpg">`)
	writeActiveArtifact(t, dir, "/en/private", `<img src="/secret.jpg">`)
	writeSiteFileGuard(t, dir, "/en/private", `{"type":"password"}`)
	private := seo.EntryForPath(base, "/en/private")
	live := seo.EntryForPath(base, "/live")
	live.Alternates = []seo.SitemapAlternate{{Lang: "en", Href: private.Loc}, {Lang: "x-default", Href: private.Loc}}
	for _, withMedia := range []bool{true, false} {
		entries, err := sitemapEntriesFromActiveHTML(withMedia, dir, base, []seo.SitemapEntry{private, live})
		if err != nil || len(entries) != 1 || entries[0].Loc != live.Loc || len(entries[0].Alternates) != 0 || (len(entries[0].Images) == 1) != withMedia {
			t.Fatalf("受保护的路由或备选语言未过滤，或公开图片丢失: %+v %v", entries, err)
		}
	}
}

func TestFeedGuardsAndInactiveHomepage(t *testing.T) {
	t.Setenv("GO_WP_SEO_FEED", "on")
	t.Setenv("GO_WP_SEO_FEED_LIMIT", "1")
	dir := t.TempDir()
	writeActiveArtifact(t, dir, "/", feedTestArticleHTML("私密首页", "私密简介"))
	writeActiveArtifact(t, dir, "/private", feedTestArticleHTML("私密文章", "私密摘要"))
	writeActiveArtifact(t, dir, "/public", feedTestArticleHTML("公开标题", "公开摘要"))
	routes := []pubmodel.RouteEntity{
		feedTestRoute("/", false, time.Unix(0, 0)),
		feedTestRoute("/private", true, time.Unix(20, 0)),
		feedTestRoute("/public", true, time.Unix(10, 0)),
	}
	s := &Service{}
	refresh := func(routes []pubmodel.RouteEntity, wantErr bool) string {
		t.Helper()
		err := s.refreshFeedWithRoutes(context.Background(), "p", "https://site.test", dir, nil, "", "off", routes)
		if (err != nil) != wantErr {
			t.Fatalf("订阅源刷新错误=%v，期望报错=%t", err, wantErr)
		}
		xml, err := os.ReadFile(filepath.Join(dir, seo.FeedFileName))
		if err != nil {
			t.Fatal(err)
		}
		return string(xml)
	}
	if !strings.Contains(refresh(routes, false), "私密文章") {
		t.Fatal("无守卫时应包含最新文章")
	}
	writeSiteFileGuard(t, dir, "/", `{"type":"member"}`)
	writeSiteFileGuard(t, dir, "/private", `{"type":"password"}`)
	for _, bad := range []bool{false, true} {
		if bad {
			writeSiteFileGuard(t, dir, "/private", `{`)
		}
		doc := refresh(routes, bad)
		if strings.Contains(doc, "私密") || strings.Contains(doc, "/private") || !strings.Contains(doc, "公开摘要") || !strings.Contains(doc, "<title>site.test</title>") {
			t.Fatalf("订阅源过滤错误: %s", doc)
		}
	}
	if err := os.Remove(filepath.Join(dir, "index", publish.GuardMetaFileName)); err != nil {
		t.Fatal(err)
	}
	if doc := refresh(nil, false); strings.Contains(doc, "私密") || strings.Contains(doc, "<item>") {
		t.Fatalf("空站引用了旧产物: %s", doc)
	}
}

func TestParentAndChildUseOwnGuardsInSitemapAndFeed(t *testing.T) {
	root := t.TempDir()
	store := publish.LocalPublicationStore{ActiveRoot: filepath.Join(root, "public", "active")}
	const base = "https://site.test"
	for path, title := range map[string]string{"/blog": "栏目", "/blog/post": "文章"} {
		loc := publish.ArtifactLocator(publish.SHA256([]byte(path)))
		dir := filepath.Join(root, loc.Key)
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "index.html"), []byte(feedTestArticleHTML(title, "摘要")), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := store.Activate(path, loc); err != nil {
			t.Fatal(err)
		}
	}
	for path, want := range map[string]string{"/blog": "栏目", "/blog/post": "文章"} {
		file, ok := activeHTMLFile(store.ActiveRoot, path)
		if doc, parsed := readFeedDoc(file); !ok || !parsed || doc.Title != want {
			t.Fatalf("%s 订阅文档错位：%+v", path, doc)
		}
	}
	writeSiteFileGuard(t, store.ActiveRoot, "/blog", `{"type":"password"}`)
	entries, err := sitemapEntriesFromActiveHTML(false, store.ActiveRoot, base, []seo.SitemapEntry{seo.EntryForPath(base, "/blog"), seo.EntryForPath(base, "/blog/post")})
	if err != nil || len(entries) != 1 || entries[0].Loc != base+"/blog/post" {
		t.Fatalf("受限父页不得进入站点地图：%+v %v", entries, err)
	}
}
