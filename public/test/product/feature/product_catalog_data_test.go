package feature

import (
	"context"
	"go_wp/internal/routers"
	"net/http"
	"net/http/httptest"
	"net/url"
	"reflect"
	"strings"
	"testing"

	productdto "go_wp/internal/module/product/dto"
	productenums "go_wp/internal/module/product/enums"
	producthttp "go_wp/internal/module/product/inbound/http"
	projectdto "go_wp/internal/module/project/dto"
	json "go_wp/pkg/jsonx"

	"go_wp/pkg/web"
)

func TestPublicCatalogFactsAndPaging(t *testing.T) {
	f := newDetailFixture(t)
	if f == nil {
		return
	}
	ctx := context.Background()
	a := f.createProduct(t, "50% 纯棉", "catalog-a", "", 129, 199)
	b := f.createProduct(t, "50xyz 棉布", "catalog-b", "", 59, 99)
	unpublished := f.createProduct(t, "无详情商品", "catalog-hidden", "", 1, 2)
	draft := f.createProduct(t, "草稿详情商品", "catalog-draft", "", 1, 2)
	published := productenums.StatusPublished
	for _, id := range []string{a, b, unpublished} {
		if _, err := f.products.Update(ctx, &productdto.UpdateReq{ID: id, Status: &published, Images: []string{"https://cdn.example.test/catalog.jpg"}}); err != nil {
			t.Fatal(err)
		}
	}
	f.publish(t, a, "/real/catalog-a")
	f.publish(t, b, "/real/catalog-b")
	f.publish(t, draft, "/real/catalog-draft")
	for _, id := range []string{a, b} {
		if err := f.db.Exec(
			`INSERT INTO site_publish_targets (project_id, site_id, entity_type, entity_id, enabled, revision, create_time, update_time) `+
				`VALUES (?, ?, 'product', ?, true, 1, now(), now()) `+
				`ON CONFLICT (site_id, entity_type, entity_id) DO UPDATE SET enabled = true, update_time = now()`,
			f.projectID, f.siteID, id,
		).Error; err != nil {
			t.Fatalf("写入商品投放关系失败: %v", err)
		}
	}
	category, err := f.products.CreateCategory(ctx, &productdto.CreateCategoryReq{ProjectID: f.projectID, Name: "目录分类", Slug: "catalog-category"})
	if err != nil {
		t.Fatal(err)
	}
	brand, err := f.products.CreateBrand(ctx, &productdto.CreateBrandReq{ProjectID: f.projectID, Name: "目录品牌", Slug: "catalog-brand"})
	if err != nil {
		t.Fatal(err)
	}
	tag, err := f.products.CreateTag(ctx, &productdto.CreateTagReq{ProjectID: f.projectID, Name: "目录标签", Slug: "catalog-tag", Kind: "manual"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = f.products.Update(ctx, &productdto.UpdateReq{ID: a, CategoryIDs: []string{category.ID}, BrandID: &brand.ID, TagIDs: []string{tag.ID}}); err != nil {
		t.Fatal(err)
	}
	engine := web.New(nil)
	hosts := productHosts{"example.com": {ProjectID: f.projectID, SiteID: f.siteID}}
	engine.Use(routers.HostScopeMiddleware(hosts))
	engine.Group("").Scene("product").JSON().GET("/api/site/product/catalog", producthttp.NewProductPublicHandle(f.products, f.products, f.products).List)
	read := func(q url.Values, status int) productdto.PublicCatalogResp {
		t.Helper()
		rec := httptest.NewRecorder()
		engine.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/site/product/catalog?"+q.Encode(), nil))
		if rec.Code != status || !strings.HasPrefix(rec.Header().Get("Content-Type"), "application/json") {
			t.Fatalf("响应错误 %d %s", rec.Code, rec.Body.String())
		}
		var body struct {
			Code    int                          `json:"code"`
			Message string                       `json:"message"`
			Data    productdto.PublicCatalogResp `json:"data"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
			t.Fatal(err)
		}
		for _, word := range []string{"costPrice", "CostPrice", "<ul", "<li", "pageText", "emptyText"} {
			if strings.Contains(rec.Body.String(), word) {
				t.Fatalf("数据接口混入内部/展示形状 %s: %s", word, rec.Body.String())
			}
		}
		if status >= 400 && body.Message == "" {
			t.Fatal("参数错误缺少归口文案")
		}
		return body.Data
	}
	// 站点由可信 Host 决定。
	read(url.Values{"sort": {"priceAsc"}, "pageSize": {"1"}}, 200)
	query := url.Values{"projectId": {f.projectID}, "siteId": {f.siteID}, "sort": {"priceAsc"}, "pageSize": {"1"}}
	first := read(query, 200)
	query.Set("page", "2")
	second := read(query, 200)
	if first.Total != 2 || second.Total != first.Total || first.Page != 1 || second.Page != 2 || len(first.Items) != 1 || len(second.Items) != 1 {
		t.Fatalf("数据/计数分页口径漂移: %+v %+v", first, second)
	}
	if !reflect.DeepEqual([]string{first.Items[0].ID, second.Items[0].ID}, []string{b, a}) {
		t.Fatalf("价格排序未先于分页: %+v %+v", first.Items, second.Items)
	}
	counts := productQueryCounts(t, f.db, func() {
		out, err := f.products.PublicCatalog(ctx, &productdto.PublicCatalogReq{ProjectID: f.projectID, Sort: "priceAsc", PageSize: 2})
		if err != nil {
			t.Fatal(err)
		}
		if len(out.Items) != 2 || !reflect.DeepEqual(out.Items[1].Tags, []string{"目录标签"}) {
			t.Fatalf("目录标签丢失: %+v", out)
		}
	})
	if counts["product_tags"] != 1 || counts["product_categories"] != 0 || counts["product_brands"] != 0 {
		t.Errorf("目录应只读一批标签: %v", counts)
	}
	item := second.Items[0]
	if item.Price == nil || *item.Price != 12900 || item.MaxPrice == nil || *item.MaxPrice != 19900 || !strings.HasSuffix(item.URL, "/real/catalog-a") || item.Images[0] != "https://cdn.example.test/catalog.jpg" {
		t.Fatalf("金额或真实路径事实错误: %+v", item)
	}
	spaced, err := f.products.PublicCatalog(ctx, &productdto.PublicCatalogReq{ProjectID: f.projectID, Sort: " priceAsc ", PageSize: 1})
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(*spaced, first) {
		t.Errorf("排序归一前后结果应相等: %+v / %+v", spaced, first)
	}
	query.Set("page", "99")
	if out := read(query, 200); !reflect.DeepEqual(out, second) || out.Pagination.Start != 2 || out.Pagination.End != 2 || out.Pagination.Pages != 2 || out.Pagination.PrevPage != 1 || out.Pagination.HasNext {
		t.Fatalf("越界请求应与实际末页及其翻页目标一致: %+v", out)
	}
	query.Del("page")
	query.Set("q", "50%")
	if out := read(query, 200); out.Total != 1 || out.Items[0].ID != a {
		t.Fatalf("LIKE通配符必须按字面检索: %+v", out)
	}
	query.Del("q")
	query.Set("filter", `{"minPrice":"100"}`)
	if out := read(query, 200); out.Total != 1 || out.Items[0].ID != a {
		t.Fatalf("筛选必须在计数与分页前下推: %+v", out)
	}
	query.Set("filter", `{"arbitrary":"x"}`)
	read(query, 400)
	query.Set("filter", "null")
	query.Set("lang", "zz-ZZ")
	if out := read(query, 200); out.Total != 0 || len(out.Items) != 0 {
		t.Fatalf("无目标语言Publication不能回退逻辑路径: %+v", out)
	}
	other, err := f.projects.Create(ctx, &projectdto.CreateReq{Name: "另一公开工程"})
	if err != nil {
		t.Fatal(err)
	}
	query.Del("lang")
	query.Set("projectId", other.ID)
	query.Set("siteId", other.ID)
	if out := read(query, 200); out.Total != first.Total {
		t.Fatalf("请求参数不得改变可信工程与站点: %+v", out)
	}
	query.Set("projectId", f.projectID)
	query.Set("pageSize", "61")
	read(query, 400)

	query.Set("pageSize", "12")
	query.Set("page", "101")
	read(query, 400)
	query.Set("page", "-1")
	read(query, 400)
	query.Set("page", "100")
	if out := read(query, 200); out.Page != 1 || len(out.Items) != 2 || out.Total != first.Total || out.Pagination.HasPagination || out.Pagination.Start != 1 || out.Pagination.End != 2 {
		t.Fatalf("第 100 页为合法请求，应夹到唯一有效页并返回全部两条: %+v", out)
	}
	query.Del("page")
	query.Set("projectId", "invalid")
	read(query, 200)
}
