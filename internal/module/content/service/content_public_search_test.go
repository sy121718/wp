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
}

func (s *publicProductSearch) EntityKind() string { return "product" }

func (s *publicProductSearch) SearchPublishedEntities(_ context.Context, project, query string, limit int) ([]*contentcontract.EntitySearchHit, error) {
	s.seenProject = project
	return s.hits, nil
}

type publicSearchIndex struct {
	paths map[string]map[string]string
	calls []string
	err   error
}

func (s *publicSearchIndex) PublishedEntityIndex(_ context.Context, project, kind, lang string) (map[string]string, error) {
	s.calls = append(s.calls, project+"/"+kind+"/"+lang)
	return s.paths[kind], s.err
}

func TestPublicSearchOnlyRealPublicationFacts(t *testing.T) {
	project := uuid.NewString()
	a, b, p, h := uuid.NewString(), uuid.NewString(), uuid.NewString(), uuid.NewString()
	products := &publicProductSearch{hits: []*contentcontract.EntitySearchHit{{ID: h, Title: "没有详情"}, {ID: p, Title: "<script>原文</script>", Subtitle: "未经截断的商品副标题"}}}
	index := &publicSearchIndex{paths: map[string]map[string]string{"article": {a: "/en/real/article"}, "product": {p: "/en/real/product"}}}
	articleSearch := &publicArticleSearch{hits: []*contentcontract.ArticleSearchHit{{ID: b, Title: "草稿不可见"}, {ID: a, Title: "原始文章标题", Excerpt: "原始摘要"}}}
	svc := &PublicSearchService{searchArticles: articleSearch.SearchArticles, entitySource: products, publications: index}
	out, err := svc.PublicSearch(context.Background(), &contentdto.PublicSearchReq{ProjectID: project, Lang: "en-US", Query: "原文", Limit: 1})
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(articleSearch.seenIDs, []string{a}) || articleSearch.seenLim != 1 {
		t.Fatalf("公开文章检索必须先按已发布ID集合裁剪再按limit截断: ids=%v limit=%d", articleSearch.seenIDs, articleSearch.seenLim)
	}
	if len(out.Articles) != 1 || out.Articles[0].ID != a || len(out.Products) != 1 || out.Products[0].ID != p || out.Products[0].Name != "<script>原文</script>" || products.seenProject != project {
		t.Fatalf("来源/公开过滤错误: %+v", out)
	}
	if !reflect.DeepEqual(index.calls, []string{project + "/article/en-US", project + "/product/en-US"}) {
		t.Fatalf("索引必须逐来源保留同一工程和语言: %+v", index.calls)
	}
	index.paths = map[string]map[string]string{}
	articleSearch.seenIDs = nil
	empty, err := svc.PublicSearch(context.Background(), &contentdto.PublicSearchReq{ProjectID: project, Query: "原文"})
	if err != nil || len(empty.Articles) != 0 || len(empty.Products) != 0 {
		t.Fatalf("空索引不能输出无URL命中: %+v %v", empty, err)
	}
	if len(articleSearch.seenIDs) != 0 {
		t.Fatalf("无已发布文章时不该再查文章表: ids=%v", articleSearch.seenIDs)
	}
	index.err = errors.New("publication unavailable")
	if _, err := svc.PublicSearch(context.Background(), &contentdto.PublicSearchReq{ProjectID: project, Query: "原文"}); err == nil {
		t.Fatal("索引失败应交由统一JSON错误出口，不能伪装无结果")
	}
}
