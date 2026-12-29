package articlelist

import (
	"strings"
	"testing"

	"go_wp/pkg/builder/core"
)

func TestArticlePublishedLink(t *testing.T) {
	rows := []map[string]any{
		{"id": "a", "slug": "guess", "url": "/en/actual/news", "title": "news", "featuredImage": "/cover.webp"},
		{"id": "b", "slug": "guess", "url": "", "title": "missing"},
		{"id": "c", "slug": "guess", "url": "javascript:alert(1)", "title": "unsafe"},
		{"id": "d", "url": "https://other.example/explicit", "title": "explicit"},
	}
	props := &Props{CollectionSource: SourceArticle}
	ctx := &core.RenderContext{Collection: &fakePager{items: rows}}
	ctx.SetSiteLinkResolver(func(path string) string { return "/en" + path })
	v, err := BuildView(alNodeOf(t, props), props, ctx)
	if err != nil || len(v.Cards) != 4 {
		t.Fatalf("构建失败 %v %v", v.Cards, err)
	}
	if v.Cards[0].Href != "/en/actual/news" || v.Cards[1].HasHref || v.Cards[2].HasHref || v.Cards[3].Href != "https://other.example/explicit" {
		t.Fatalf("地址不符 %+v", v.Cards)
	}
	html := alRenderTemplate(t, v)
	if strings.Count(html, `href="/en/actual/news"`) != 3 || strings.Contains(html, "guess") || strings.Contains(html, "javascript:") {
		t.Fatalf("卡片未共享真实地址 %s", html)
	}
	props.LinkPrefix = "/manual"
	v = alBuild(t, props, &fakePager{items: rows})
	if v.Cards[0].Href != "/manual/guess" {
		t.Fatalf("手动前缀被覆盖 %q", v.Cards[0].Href)
	}
}

func TestArticleHrefPathSafety(t *testing.T) {
	for raw, want := range map[string]string{
		"/中文":                  "/%E4%B8%AD%E6%96%87",
		"/%E4%B8%AD":           "/%E4%B8%AD",
		"//other.example/path": "",
		"javascript:alert(1)":  "",
	} {
		if got := articleHref(map[string]any{"url": raw}, "", false); got != want {
			t.Errorf("地址 %q 得到 %q，期望 %q", raw, got, want)
		}
	}
}
