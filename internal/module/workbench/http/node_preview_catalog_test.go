package workbenchhttp

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	workbenchdto "go_wp/internal/module/workbench/dto"
	"go_wp/pkg/builder/core"
	json "go_wp/pkg/jsonx"
	pageview "go_wp/pkg/view"
	"go_wp/pkg/web"
)

type nodeProductSource struct {
	stubProductSearch
	filters, project, lang string
}

func (s *nodeProductSource) CollectionSchemas(context.Context) ([]core.CollectionSchema, error) {
	return []core.CollectionSchema{{Source: "content:product"}}, nil
}

func (s *nodeProductSource) CollectionFilterOptions(ctx context.Context, source, project string) (core.CollectionFilterOptions, error) {
	s.filters, s.project, s.lang = source, core.BuildProjectID(ctx), core.BuildLang(ctx)
	return core.CollectionFilterOptions{Brands: []core.CollectionFilterChoice{{ID: "b1", Name: "局部刷新品牌"}}}, nil
}

func TestNodePreviewProductCollectionAndFilters(t *testing.T) {
	products := new(nodeProductSource)
	registry := core.NewCollectionRegistry()
	if err := registry.Register(products); err != nil {
		t.Fatal(err)
	}
	module := NewWorkbenchModule(WorkbenchDeps{Collections: registry, Products: products})
	router := web.New(nil)
	pageview.InstallOnRouter(router)
	router.JSON().POST("/workbench/preview/node", module.handle.NodePreview)
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/workbench/preview/node", strings.NewReader(`{"node":{"id":"p","type":"core.productList","props":{"collectionSource":"content:product","dataMode":"collection","layout":"pagedGrid","pageSize":12,"page":1}},"projectId":"project-one","lang":"en-US"}`))
	req.Header.Set("Content-Type", "application/json")
	router.ServeHTTP(rec, req)
	var got struct{ Data workbenchdto.NodePreviewResp }
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil || rec.Code != 200 {
		t.Fatalf("节点预览失败 %v %s", err, rec.Body.String())
	}
	if products.filters != "content:product" || products.project != "project-one" || products.lang != "en-US" || products.pagerCalls != 1 || products.resolveCalls != 0 {
		t.Fatalf("局部刷新未按工程语言使用商品集合和分页。商品 %+v", products)
	}
	for _, text := range []string{"局部刷新品牌", "商品1", "data-site-catalog"} {
		if !strings.Contains(got.Data.HTML, text) {
			t.Fatalf("局部预览缺 %q，返回 %s", text, got.Data.HTML)
		}
	}
}
