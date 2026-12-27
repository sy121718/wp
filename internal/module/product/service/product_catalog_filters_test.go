package productservice_test

import (
	"context"
	"strings"
	"testing"

	"github.com/google/uuid"

	"go_wp/internal/builder/commerceport"
	productcontract "go_wp/internal/module/product/contract"
	productdto "go_wp/internal/module/product/dto"
	productservice "go_wp/internal/module/product/service"
	"go_wp/pkg/builder/core"
	json "go_wp/pkg/jsonx"
	"go_wp/public/test/support"
)

func TestCatalogSiteFiltersAndSearch(t *testing.T) {
	db := support.NewMigratedPGTestDB(t)
	run := func(sql string, args ...any) {
		t.Helper()
		if err := db.Exec(sql, args...).Error; err != nil {
			t.Fatal(err)
		}
	}
	pid, foreign := uuid.NewString(), uuid.NewString()
	support.SeedProjectRow(t, db, pid, "目录工程")
	support.SeedProjectRow(t, db, foreign, "其它工程")
	site := ensureDefaultTestSite(t, db, pid)
	other := uuid.NewString()
	run("INSERT INTO sites (id,project_id,code,name,status,is_default) VALUES (?,?,'other','另一站点','active',false)", other, pid)
	seedListProductsBulk(t, db, pid, 1, 12)
	var ids []string
	if err := db.Raw("SELECT id FROM products WHERE project_id=? ORDER BY sort", pid).Scan(&ids).Error; err != nil || len(ids) != 12 {
		t.Fatalf("读商品 %v %v", ids, err)
	}
	for _, id := range ids {
		seedCatalogPublication(t, db, pid, "product", id, "detail", "zh-CN", "/catalog/"+id, "")
	}
	run("UPDATE site_publish_targets SET enabled=false WHERE entity_id=?", ids[0])
	run("UPDATE products SET status='draft' WHERE id=?", ids[1])
	parent, cat, brand, tag := uuid.NewString(), uuid.NewString(), uuid.NewString(), uuid.NewString()
	run("INSERT INTO product_categories(id,project_id,name,slug) VALUES (?,?,'父类','parent')", parent, pid)
	run("INSERT INTO product_categories(id,project_id,name,slug,parent_id) VALUES (?,?,'子类','child',?)", cat, pid, parent)
	run("INSERT INTO product_brands(id,project_id,name,slug) VALUES (?,?,'主品牌','brand'),(gen_random_uuid(),?,'未投放品牌','hidden'),(gen_random_uuid(),?,'其它工程','foreign')", brand, pid, pid, foreign)
	run("INSERT INTO product_tags(id,project_id,name,slug,kind,rule_type) VALUES (?,?,'春季','spring','manual','')", tag, pid)
	run(`INSERT INTO product_attributes(project_id,key,name,"values") VALUES (?,'color','颜色','[{"key":"red","label":"红"},{"key":"blue","label":"蓝"},{"key":"gray","label":"灰"}]')`, pid)
	run(`UPDATE products SET primary_category_id=?,brand_id=?,tag_ids=jsonb_build_array(?::text),subtitle='夏日50%_折' WHERE project_id=? AND (sort<=2 OR sort>=10)`, cat, brand, tag, pid)
	run("UPDATE products SET brand_id=(SELECT id FROM product_brands WHERE slug='hidden') WHERE id=?", ids[0])
	run(`INSERT INTO product_variants(product_id,sku_code,price,enabled,option_values)
		SELECT id,sku_code,18,true,'{"color":"red","size":"l"}' FROM products WHERE project_id=? AND sort IN (1,2,11,12)`, pid)
	run(`INSERT INTO product_variants(product_id,sku_code,price,enabled,option_values) VALUES
		(?,'bad-color',18,true,'{"color":"blue","size":"l"}'),
		(?,'bad-size',80,true,'{"color":"red","size":"s"}'),
		(?,'disabled',18,false,'{"color":"gray","size":"l"}')`, ids[9], ids[9], ids[9])
	// 第 124 件只有工程数据，未投放。预览应先按整库排序，再取第一页。
	seedListProductsBulk(t, db, pid, 13, 124)
	run("INSERT INTO product_variants(product_id,sku_code,price,enabled) SELECT id,sku_code,99.99,true FROM products WHERE project_id=? AND sort=124", pid)
	store := &countingStore{}
	svc := productservice.NewService(db, nqueryProjectStub{projectID: pid}, stubMasterDataChanges{}, store)
	ctx := core.WithBuildLang(core.WithBuildProjectID(context.Background(), pid), "zh-CN")
	const source = productcontract.CollectionSourceProduct
	preview, err := svc.CollectionFilterOptions(ctx, source, pid)
	if err != nil || len(preview.Brands) != 2 || len(preview.Attributes) != 1 || len(preview.Attributes[0].Values) != 3 || store.calls > 2 {
		t.Fatalf("工程预览候选 %+v %v，译文调用 %d", preview, err, store.calls)
	}
	top, err := svc.ResolveCollectionPage(ctx, source, core.CollectionQuery{Filter: map[string]string{"status": "published"}, Limit: 1, OrderBy: "priceDesc"})
	if err != nil || top.Total != 123 || len(top.Items) != 1 || top.Items[0]["name"] != "商品 124" {
		t.Fatalf("预览只在前100件排序 %v %v", top, err)
	}
	published := commerceport.WithCatalogSite(ctx, site)
	options, err := svc.CollectionFilterOptions(published, source, pid)
	if err != nil || len(options.Brands) != 1 || options.Brands[0].ID != brand || len(options.Categories) != 2 || len(options.Tags) != 1 || len(options.Attributes) != 1 || len(options.Attributes[0].Values) != 2 {
		t.Fatalf("站点候选 %+v %v", options, err)
	}
	for _, row := range options.Categories {
		if row.ID == cat && (row.Count != 3 || row.ParentID != parent) {
			t.Fatalf("分类统计 %+v", row)
		}
	}
	for _, scope := range []context.Context{commerceport.WithCatalogSite(ctx, ""), commerceport.WithCatalogSite(ctx, other), core.WithBuildLang(published, "en-US")} {
		got, err := svc.CollectionFilterOptions(scope, source, pid)
		if err != nil || len(got.Brands)+len(got.Categories)+len(got.Tags)+len(got.Attributes) > 0 {
			t.Fatalf("越界候选 %+v %v", got, err)
		}
		page, err := svc.ResolveCollectionPage(scope, source, core.CollectionQuery{Limit: 2})
		if err != nil || page.Total != 0 || len(page.Items) != 0 {
			t.Fatalf("越界商品 %+v %v", page, err)
		}
	}
	picked, err := svc.ResolveCollection(published, source, map[string]string{"ids": strings.Join([]string{ids[0], ids[11], ids[1], ids[10]}, ",")})
	if err != nil || len(picked) != 2 || picked[0]["id"] != ids[11] || picked[1]["id"] != ids[10] || !strings.HasSuffix(picked[0]["url"].(string), "/catalog/"+ids[11]) {
		t.Fatalf("指定商品可见范围 %v %v", picked, err)
	}
	filter := map[string]string{"categoryIds": cat, "brandIds": brand, "tagIds": tag, "option.color": "red", "option.size": "l", "minPrice": "10", "maxPrice": "20"}
	raw, err := json.Marshal(filter)
	if err != nil {
		t.Fatal(err)
	}
	req := &productdto.PublicCatalogReq{ProjectID: pid, SiteID: site, Lang: "zh-CN", PageSize: 1, Page: 1}
	first, err := svc.PublicCatalog(ctx, req)
	if err != nil || first.Total != 10 || len(first.Items) != 1 || first.Items[0].ID != ids[2] {
		t.Fatalf("未筛选首屏 %+v %v", first, err)
	}
	req.Query = "50%_"
	req.Filter = string(raw)
	for n, want := range ids[10:] {
		req.Page = n + 1
		live, err := svc.PublicCatalog(ctx, req)
		if err != nil || live.Total != 2 || len(live.Items) != 1 || live.Items[0].ID != want || live.Pagination.Pages != 2 {
			t.Fatalf("搜索第 %d 页 %+v %v", n+1, live, err)
		}
		compiled, err := svc.ResolveCollectionPage(published, source, core.CollectionQuery{Filter: filter, Limit: 1, Offset: n})
		if err != nil || compiled.Total != 2 || len(compiled.Items) != 1 || compiled.Items[0]["id"] != want {
			t.Fatalf("静态第 %d 页 %v %v", n+1, compiled, err)
		}
	}
	run("UPDATE product_variants SET price = 18.99 WHERE product_id=?", ids[11])
	sorted, err := svc.ResolveCollectionPage(published, source, core.CollectionQuery{Filter: filter, Limit: 1, OrderBy: "priceDesc"})
	if err != nil || sorted.Total != 2 || len(sorted.Items) != 1 || sorted.Items[0]["id"] != ids[11] {
		t.Fatalf("未在分页前全量排序 %v %v", sorted, err)
	}
	for _, raw := range []string{"NaN", "1.001", "1e5", "999999999999999999.99"} {
		if _, err := svc.ResolveCollection(published, source, map[string]string{"minPrice": raw}); err == nil {
			t.Fatalf("接受非法价格 %q", raw)
		}
	}
	req.Query = "商品 011"
	req.Page = 1
	found, err := svc.PublicCatalog(ctx, req)
	if err != nil || found.Total != 1 || len(found.Items) != 1 || found.Items[0].ID != ids[10] {
		t.Fatalf("搜索名称 %+v %v", found, err)
	}
}
