package contentservice

import (
	"context"
	"errors"
	contentcontract "go_wp/internal/module/content/contract"
	contentdto "go_wp/internal/module/content/dto"
	"reflect"
	"testing"

	"github.com/google/uuid"
)

type publicArticleSearch struct {
	hits    []*contentcontract.ArticleSearchHit
	err     error
	seenIDs []string
	seenLim int
}

func (s *publicArticleSearch) SearchArticles(_ context.Context, _ string, _ string, allowedIDs []string, limit int) ([]*contentcontract.ArticleSearchHit, error) {
	s.seenIDs = append([]string(nil), allowedIDs...)
	s.seenLim = limit
	return s.hits, s.err
}

type publicProductSearch struct {
	hits        []*contentcontract.EntitySearchHit
	seenProject string
	seenIDs     []string
	seenLim     int
	calls       int
}

func (s *publicProductSearch) EntityKind() string { return "product" }

func (s *publicProductSearch) SearchPublishedEntities(_ context.Context, project, query string, publishedIDs []string, limit int) ([]*contentcontract.EntitySearchHit, error) {
	s.calls++
	s.seenProject = project
	s.seenIDs = append([]string(nil), publishedIDs...)
	s.seenLim = limit
	return s.hits, nil
}

type publicSearchIndex struct {
	paths       map[string]map[string]string
	scopedPaths map[string]map[string]map[string]string
	calls       []string
	err         error
}

func (s *publicSearchIndex) PublishedEntityIndex(_ context.Context, project, site, kind, lang string) (map[string]string, error) {
	s.calls = append(s.calls, project+"/"+site+"/"+kind+"/"+lang)
	if s.scopedPaths != nil {
		return s.scopedPaths[site+"/"+lang][kind], s.err
	}
	return s.paths[kind], s.err
}

func TestPublicSearchOnlyRealPublicationFacts(t *testing.T) {
	project := uuid.NewString()
	site := uuid.NewString()
	a, b, p, h := uuid.NewString(), uuid.NewString(), uuid.NewString(), uuid.NewString()
	products := &publicProductSearch{hits: []*contentcontract.EntitySearchHit{{ID: h, Title: "没有详情"}, {ID: p, Title: "<script>原文</script>", Subtitle: "未经截断的商品副标题"}}}
	index := &publicSearchIndex{paths: map[string]map[string]string{"article": {a: "/en/real/article"}, "product": {p: "/en/real/product"}}}
	articleSearch := &publicArticleSearch{hits: []*contentcontract.ArticleSearchHit{{ID: b, Title: "草稿不可见"}, {ID: a, Title: "原始文章标题", Excerpt: "原始摘要"}}}
	svc := &PublicSearchService{searchArticles: articleSearch.SearchArticles, entitySource: products, publications: index}
	out, err := svc.PublicSearch(context.Background(), &contentdto.PublicSearchReq{ProjectID: project, SiteID: site, Lang: "en-US", Query: "原文", Limit: 1})
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(articleSearch.seenIDs, []string{a}) || articleSearch.seenLim != 1 {
		t.Fatalf("公开文章检索必须先按已发布ID集合裁剪再按limit截断: ids=%v limit=%d", articleSearch.seenIDs, articleSearch.seenLim)
	}
	if len(out.Articles) != 1 || out.Articles[0].ID != a || len(out.Products) != 1 || out.Products[0].ID != p || out.Products[0].Name != "<script>原文</script>" || products.seenProject != project {
		t.Fatalf("来源/公开过滤错误: %+v", out)
	}
	if !reflect.DeepEqual(products.seenIDs, []string{p}) || products.seenLim != 1 {
		t.Fatalf("商品必须先裁剪本站ID再按limit取数: ids=%v limit=%d", products.seenIDs, products.seenLim)
	}
	if !reflect.DeepEqual(index.calls, []string{project + "/" + site + "/article/en-US", project + "/" + site + "/product/en-US"}) {
		t.Fatalf("索引必须逐来源保留同一工程、可信站点和语言: %+v", index.calls)
	}
	index.paths = map[string]map[string]string{}
	articleSearch.seenIDs = nil
	productCalls := products.calls
	empty, err := svc.PublicSearch(context.Background(), &contentdto.PublicSearchReq{ProjectID: project, SiteID: site, Query: "原文"})
	if err != nil || len(empty.Articles) != 0 || len(empty.Products) != 0 {
		t.Fatalf("空索引不能输出无URL命中: %+v %v", empty, err)
	}
	if len(articleSearch.seenIDs) != 0 {
		t.Fatalf("无已发布文章时不该再查文章表: ids=%v", articleSearch.seenIDs)
	}
	if products.calls != productCalls {
		t.Fatalf("无已发布商品时不得调用商品来源: before=%d after=%d", productCalls, products.calls)
	}
	index.err = errors.New("publication unavailable")
	if _, err := svc.PublicSearch(context.Background(), &contentdto.PublicSearchReq{ProjectID: project, SiteID: site, Query: "原文"}); err == nil {
		t.Fatal("索引失败应交由统一JSON错误出口，不能伪装无结果")
	}
}

func TestPublicSearchRequiresTrustedSite(t *testing.T) {
	svc := &PublicSearchService{}
	for _, site := range []string{"", "invalid"} {
		if _, err := svc.PublicSearch(context.Background(), &contentdto.PublicSearchReq{ProjectID: uuid.NewString(), SiteID: site, Query: "搜索"}); err == nil {
			t.Fatalf("缺少有效可信站点不应执行公开搜索: %q", site)
		}
	}
}

func TestPublicSearchIsolatesSiteAndLanguageResults(t *testing.T) {
	project, siteA, siteB := uuid.NewString(), uuid.NewString(), uuid.NewString()
	a, b, p, q := uuid.NewString(), uuid.NewString(), uuid.NewString(), uuid.NewString()
	index := &publicSearchIndex{scopedPaths: map[string]map[string]map[string]string{
		siteA + "/zh-CN": {"article": {a: "/a/zh/article"}, "product": {p: "/a/zh/product"}},
		siteA + "/en-US": {"article": {b: "/a/en/article"}, "product": {q: "/a/en/product"}},
		siteB + "/en-US": {"article": {a: "/b/en/article"}, "product": {p: "/b/en/product"}},
	}}
	articles := &publicArticleSearch{hits: []*contentcontract.ArticleSearchHit{{ID: a, Title: "甲"}, {ID: b, Title: "乙"}}}
	products := &publicProductSearch{hits: []*contentcontract.EntitySearchHit{{ID: p, Title: "甲商品"}, {ID: q, Title: "乙商品"}}}
	svc := &PublicSearchService{searchArticles: articles.SearchArticles, entitySource: products, publications: index}
	for _, tc := range []struct{ site, lang, articleID, productID, prefix string }{
		{siteA, "zh-CN", a, p, "/a/zh/"},
		{siteA, "en-US", b, q, "/a/en/"},
		{siteB, "en-US", a, p, "/b/en/"},
	} {
		t.Run(tc.prefix, func(t *testing.T) {
			index.calls = nil
			out, err := svc.PublicSearch(context.Background(), &contentdto.PublicSearchReq{ProjectID: project, SiteID: tc.site, Lang: tc.lang, Query: "商品"})
			if err != nil {
				t.Fatal(err)
			}
			if len(out.Articles) != 1 || out.Articles[0].ID != tc.articleID || out.Articles[0].URL != tc.prefix+"article" || len(out.Products) != 1 || out.Products[0].ID != tc.productID || out.Products[0].URL != tc.prefix+"product" {
				t.Fatalf("站点与语言必须决定实际命中及路径: %+v", out)
			}
			if !reflect.DeepEqual(articles.seenIDs, []string{tc.articleID}) || !reflect.DeepEqual(products.seenIDs, []string{tc.productID}) {
				t.Fatalf("来源候选必须按站点与语言隔离: articles=%v products=%v", articles.seenIDs, products.seenIDs)
			}
			if !reflect.DeepEqual(index.calls, []string{project + "/" + tc.site + "/article/" + tc.lang, project + "/" + tc.site + "/product/" + tc.lang}) {
				t.Fatalf("索引参数范围不符: %v", index.calls)
			}
		})
	}
}
