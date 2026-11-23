package pubservice

import (
	"context"
	"strings"

	pubmodel "go_wp/internal/module/publication/model"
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
