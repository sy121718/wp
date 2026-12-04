package pubservice

import (
	"context"
	"errors"
	"testing"

	pubmodel "go_wp/internal/module/publication/model"
	"go_wp/pkg/seo"
)

type stubPageKinds struct {
	kinds map[string]string
	err   error
}

func (s stubPageKinds) KindsOfPaths(context.Context, string, []string) (map[string]string, error) {
	if s.err != nil {
		return nil, s.err
	}
	return s.kinds, nil
}

func testStrPtr(value string) *string { return &value }

func TestGroupSitemapEntriesSplitsPagesArticlesProducts(t *testing.T) {
	base := "https://e.com"
	routes := []pubmodel.RouteEntity{
		{Path: "/", PageID: testStrPtr("page-home")},
		{Path: "/about", PageID: testStrPtr("page-about")},
		{Path: "/blog/a", PageID: testStrPtr("page-article")},
		{Path: "/p/1", PresentationID: testStrPtr("product-1")},
	}
	entries := sitemapEntriesWithRoutes(base, routes, nil, "", "off")
	svc := &Service{pageKinds: stubPageKinds{kinds: map[string]string{
		"/": "home", "/about": "page", "/blog/a": "article",
	}}}
	groups, err := svc.groupSitemapEntries(context.Background(), "p-1", base, routes, entries)
	if err != nil {
		t.Fatalf("groupSitemapEntries: %v", err)
	}
	if len(groups) != 3 {
		t.Fatalf("应分为 3 组，实际 %d: %+v", len(groups), groups)
	}
	if groups[0].Name != sitemapGroupPages || len(groups[0].Entries) != 2 {
		t.Errorf("pages 组不符: %+v", groups[0])
	}
	if groups[1].Name != sitemapGroupArticles || len(groups[1].Entries) != 1 ||
		groups[1].Entries[0].Loc != "https://e.com/blog/a" {
		t.Errorf("articles 组不符: %+v", groups[1])
	}
	if groups[2].Name != sitemapGroupProducts || len(groups[2].Entries) != 1 ||
		groups[2].Entries[0].Loc != "https://e.com/p/1" {
		t.Errorf("products 组不符: %+v", groups[2])
	}
}

func TestGroupSitemapEntriesPropagatesKindLookupError(t *testing.T) {
	base := "https://e.com"
	routes := []pubmodel.RouteEntity{{Path: "/", PageID: testStrPtr("page-home")}}
	entries := []seo.SitemapEntry{seo.EntryForPath(base, "/")}
	svc := &Service{pageKinds: stubPageKinds{err: errors.New("page lookup failed")}}
	if _, err := svc.groupSitemapEntries(context.Background(), "p-1", base, routes, entries); err == nil {
		t.Fatal("页面类型查询失败时必须交给调用方回退默认 sitemap")
	}
}

// 本地化 slug 与主语言不同时，sitemap 的 hreflang 仍按实体互指，而不是按路径前缀猜。
func TestSitemapAlternatesGroupByEntityAcrossLocalizedSlugs(t *testing.T) {
	base := "https://e.com"
	routes := []pubmodel.RouteEntity{
		{Path: "/about", PageID: testStrPtr("page-about")},
		{Path: "/en/about-us", PageID: testStrPtr("page-about")},
		{Path: "/contact", PageID: testStrPtr("page-contact")},
	}
	entries := sitemapEntriesWithRoutes(base, routes, []string{"zh-CN", "en-US"}, "zh-CN", "default_plain")
	byLoc := make(map[string]seo.SitemapEntry, len(entries))
	for _, e := range entries {
		byLoc[e.Loc] = e
	}
	about, ok := byLoc["https://e.com/about"]
	if !ok {
		t.Fatalf("缺少 /about 条目: %+v", byLoc)
	}
	alts := map[string]string{}
	for _, a := range about.Alternates {
		alts[a.Lang] = a.Href
	}
	if alts["en-US"] != "https://e.com/en/about-us" {
		t.Fatalf("en 的 hreflang 应指向本地化 slug：%+v", alts)
	}
	if alts["zh-CN"] != "https://e.com/about" || alts["x-default"] != "https://e.com/about" {
		t.Fatalf("默认语言与 x-default 应指向主语言路径：%+v", alts)
	}
	if contact := byLoc["https://e.com/contact"]; len(contact.Alternates) != 0 {
		t.Fatalf("只有一个语种的页面不应产出 hreflang：%+v", contact.Alternates)
	}
}
