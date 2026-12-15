package pubservice

import (
	"context"
	"strings"
	"time"

	pubmodel "go_wp/internal/module/publication/model"
	"go_wp/pkg/i18n"
	"go_wp/pkg/seo"
)

const (
	sitemapModeDefault = "default"
	sitemapModeSplit   = "split"

	sitemapGroupPages    = "pages"
	sitemapGroupArticles = "articles"
	sitemapGroupProducts = "products"
)

var sitemapGroupOrder = []string{sitemapGroupPages, sitemapGroupArticles, sitemapGroupProducts}

func routePaths(routes []pubmodel.RouteEntity) []string {
	out := make([]string, 0, len(routes))
	for _, route := range routes {
		if strings.TrimSpace(route.Path) == "" {
			continue
		}
		out = append(out, route.Path)
	}
	return out
}

// groupSitemapEntries 按路由归属把整站条目分成页面 / 文章 / 商品。
// 页面类型来自 page 契约；展示实例路由当前归入商品。分类失败由调用方回退默认 sitemap。
func (s *Service) groupSitemapEntries(ctx context.Context, projectID, baseURL string,
	routes []pubmodel.RouteEntity, entries []seo.SitemapEntry) ([]seo.SitemapGroup, error) {
	pathGroup := make(map[string]string, len(routes))
	pagePaths := make([]string, 0, len(routes))
	for _, route := range routes {
		if route.PresentationID != nil {
			pathGroup[route.Path] = sitemapGroupProducts
			continue
		}
		pagePaths = append(pagePaths, route.Path)
	}
	kinds := map[string]string{}
	if s.pageKinds != nil && len(pagePaths) > 0 {
		resolved, err := s.pageKinds.KindsOfPaths(ctx, projectID, pagePaths)
		if err != nil {
			return nil, err
		}
		kinds = resolved
	}
	for _, route := range routes {
		if route.PresentationID != nil {
			continue
		}
		if kinds[route.Path] == "article" {
			pathGroup[route.Path] = sitemapGroupArticles
		} else {
			pathGroup[route.Path] = sitemapGroupPages
		}
	}
	byGroup := map[string][]seo.SitemapEntry{}
	for _, entry := range entries {
		relative := strings.TrimPrefix(entry.Loc, strings.TrimRight(baseURL, "/"))
		group := pathGroup[relative]
		if group == "" {
			group = sitemapGroupPages
		}
		byGroup[group] = append(byGroup[group], entry)
	}
	out := make([]seo.SitemapGroup, 0, len(sitemapGroupOrder))
	for _, name := range sitemapGroupOrder {
		if len(byGroup[name]) == 0 {
			continue
		}
		out = append(out, seo.SitemapGroup{Name: name, Entries: byGroup[name]})
	}
	return out, nil
}

// sitemapEntriesWithRoutes 按实体归属把同一实体的多语种路径收成一组：
// 同实体不同语种互为 alternate，不靠逻辑路径前缀猜测对应关系。
func sitemapEntriesWithRoutes(baseURL string, routes []pubmodel.RouteEntity, langs []string, defaultLang, siteLangMode string) []seo.SitemapEntry {
	paths := routePaths(routes)
	updatedAt := make(map[string]time.Time, len(routes))
	for _, r := range routes {
		if strings.TrimSpace(r.Path) != "" {
			updatedAt[r.Path] = r.UpdatedAt
		}
	}
	entries := make([]seo.SitemapEntry, 0, len(paths))
	for _, p := range paths {
		entries = append(entries, seo.EntryForPathAt(baseURL, p, updatedAt[p]))
	}
	if !i18n.SiteLangURLsSeparated(i18n.SiteLangURLMode(siteLangMode)) || len(langs) < 2 {
		return entries
	}
	rule, ok := siteLangRule(langs, defaultLang, siteLangMode)
	if !ok {
		return entries
	}
	ownerOf := make(map[string]string, len(routes))
	for _, r := range routes {
		switch {
		case r.PageID != nil && strings.TrimSpace(*r.PageID) != "":
			ownerOf[r.Path] = "page:" + strings.TrimSpace(*r.PageID)
		case r.PresentationID != nil && strings.TrimSpace(*r.PresentationID) != "":
			ownerOf[r.Path] = "pres:" + strings.TrimSpace(*r.PresentationID)
		}
	}
	group := make(map[string]map[string]string, len(ownerOf))
	for _, r := range routes {
		owner, ok := ownerOf[r.Path]
		if !ok {
			continue
		}
		lang, _, ok := rule.Locate(r.Path, langs)
		if !ok {
			continue
		}
		if group[owner] == nil {
			group[owner] = map[string]string{}
		}
		if _, exists := group[owner][lang]; !exists {
			group[owner][lang] = r.Path
		}
	}
	out := make([]seo.SitemapEntry, 0, len(entries))
	for _, entry := range entries {
		p := strings.TrimPrefix(entry.Loc, strings.TrimRight(baseURL, "/"))
		if owner, ok := ownerOf[p]; ok {
			if g := group[owner]; len(g) > 1 {
				for _, l := range langs {
					if alt, exists := g[l]; exists {
						entry.Alternates = append(entry.Alternates, seo.SitemapAlternate{Lang: l, Href: seo.JoinURL(baseURL, alt)})
					}
				}
				if alt, exists := g[defaultLang]; exists {
					entry.Alternates = append(entry.Alternates, seo.SitemapAlternate{Lang: "x-default", Href: seo.JoinURL(baseURL, alt)})
				}
			}
		}
		out = append(out, entry)
	}
	return out
}
