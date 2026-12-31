package productservice_test

import (
	"context"
	"slices"
	"strings"
	"testing"

	"github.com/google/uuid"

	productcontract "go_wp/internal/module/product/contract"
	productdto "go_wp/internal/module/product/dto"
	productservice "go_wp/internal/module/product/service"
	workbenchdto "go_wp/internal/module/workbench/dto"
	workbenchservice "go_wp/internal/module/workbench/service"
	"go_wp/pkg/builder/core"
	json "go_wp/pkg/jsonx"
	"go_wp/pkg/validate"
	"go_wp/public/test/support"
)

// 直接接入工作台的真实取数端口，避免桩忽略集合名、过滤条件或分页顺序。
func TestWorkbenchProductPicker(t *testing.T) {
	db := support.NewMigratedPGTestDB(t)
	pid, other := uuid.NewString(), uuid.NewString()
	support.SeedProjectRow(t, db, pid, "选品")
	support.SeedProjectRow(t, db, other, "另一工程")
	products := productservice.NewService(db, nqueryProjectStub{projectID: pid}, stubMasterDataChanges{}, nil)
	svc := workbenchservice.New(nil, nil, nil, nil, products, nil)
	ctx := core.WithBuildProjectID(context.Background(), pid)
	seedListProductsBulk(t, db, pid, 1, 60)
	var ids []string
	if err := db.Raw("SELECT id FROM products WHERE project_id=? ORDER BY sort DESC", pid).Scan(&ids).Error; err != nil || len(ids) != 60 {
		t.Fatalf("读商品 %v %v", ids, err)
	}
	one, two, draft, foreign := ids[0], ids[1], ids[2], uuid.NewString()
	if err := db.Exec("UPDATE products SET status='draft',sort=0 WHERE id=?", draft).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Exec("INSERT INTO products (id,project_id,name,slug,status,sku_code) VALUES (?,?, '商品 060','other','published','SKU-060')", foreign, other).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Exec("UPDATE products SET subtitle=?,default_image='/static/images/item.webp' WHERE id=?", `夏日50%_\折`, one).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Exec(`INSERT INTO product_variants(product_id,sku_code,enabled,sku_lines) VALUES
        (?, ?,true,'[{"sku_code":"part-501","qty":1}]'),
        (?, ?,true,'[]'),(?, ?,true,'[]'),(?, ?,true,'[]'),(?, ?,true,'[]'),(?, ?,false,'[]')`,
		one, `v-50%_\折-A`, one, `v-50%_\折-B`, two, "v-50XX折-B", draft, `v-50%_\折-C`, foreign, `v-50%_\折-D`, two, "disabled-code").Error; err != nil {
		t.Fatal(err)
	}

	check := func(t *testing.T, q string, requested []string, limit int, want ...string) {
		t.Helper()
		hits, err := svc.ProductSearchItems(ctx, pid, q, requested, limit)
		if err != nil {
			t.Fatal(err)
		}
		got := make([]string, 0, len(hits))
		for _, hit := range hits {
			got = append(got, hit.ID)
			if hit.ID == one && (hit.Name != "商品 060" || hit.Slug != "p-060" || hit.SKU != "SKU-060" || hit.DefaultImage != "/static/images/item.webp") {
				t.Fatalf("回显字段不完整 %+v", hit)
			}
		}
		if !slices.Equal(got, want) {
			t.Fatalf("关键词 %q 选择 %v 实际 %v，期望 %v", q, requested, got, want)
		}
	}
	t.Run("名称副标题商品编码及启用规格按字面匹配", func(t *testing.T) {
		for _, q := range []string{"商品 060", `夏日50%_\折`, "sku-060", `V-50%_\折`, "PART-501"} {
			check(t, q, nil, 20, one)
		}
		for _, q := range []string{"disabled-code", "SKU-058", "' OR 1=1 --"} {
			check(t, q, nil, 20)
		}
		if found, err := products.SearchPublishedEntities(ctx, pid, "PART-501", []string{one}, 20); err != nil || len(found) != 0 {
			t.Fatalf("公开检索不应暴露内部规格：%v %v", found, err)
		}
		if found, err := svc.ProductSearchItems(ctx, other, "SKU-060", nil, 20); err != nil || len(found) != 0 {
			t.Fatalf("请求覆盖工程作用域：%v %v", found, err)
		}
	})
	t.Run("默认列表和回显只交付同工程已发布商品", func(t *testing.T) {
		check(t, "", nil, 2, ids[59], ids[58])
		check(t, "忽略关键词", []string{draft, foreign, one, two, one}, 1, one, two)
		check(t, "", []string{uuid.NewString()}, 20)
		check(t, "", []string{""}, 20)
		requested := append([]string{one, two}, ids[3:51]...)
		check(t, "", requested, 20, requested...)
		if err := validate.Validate(&workbenchdto.ProductSearchReq{ProjectID: pid, IDs: requested}); err != nil {
			t.Fatal(err)
		}
		for _, invalid := range [][]string{ids[:51], {""}, {"not-an-id"}} {
			if err := validate.Validate(&workbenchdto.ProductSearchReq{ProjectID: pid, IDs: invalid}); err == nil {
				t.Fatalf("接受了非法 ID 列表 %v", invalid)
			}
		}
	})
	t.Run("指定顺序先于分页且空筛选不退回全库", func(t *testing.T) {
		query := func(raw string, offset int) core.CollectionPage {
			t.Helper()
			page, err := products.ResolveCollectionPage(ctx, productcontract.CollectionSourceProduct, core.CollectionQuery{Filter: map[string]string{"ids": raw}, Limit: 1, Offset: offset})
			if err != nil {
				t.Fatal(err)
			}
			return page
		}
		requested := strings.Join([]string{draft, one, one, foreign, two}, ",")
		for pageNum, want := range []string{one, two} {
			page := query(requested, pageNum)
			if page.Total != 2 || len(page.Items) != 1 || page.Items[0]["id"] != want {
				t.Fatalf("第 %d 页 %+v", pageNum, page)
			}
		}
		for _, raw := range []string{"", ", ,", uuid.NewString(), draft + "," + foreign} {
			page := query(raw, 0)
			if len(page.Items) != 0 || page.Total != 0 {
				t.Fatalf("指定 %q 不应查出其他商品 %+v", raw, page)
			}
		}
		for _, raw := range []string{"not-an-id", strings.Join(ids[:51], ",")} {
			if _, err := products.ResolveCollection(ctx, productcontract.CollectionSourceProduct, map[string]string{"ids": raw}); err == nil {
				t.Fatalf("接受非法筛选 %q", raw)
			}
		}
	})
	t.Run("搜索与回显一致且商品码优先于规格码", func(t *testing.T) {
		single, tied, disabled, empty := ids[6], ids[7], ids[8], ids[9]
		if err := db.Exec("UPDATE products SET sku_code='', name='同名选品' WHERE id IN ?", []string{single, tied, disabled, empty}).Error; err != nil {
			t.Fatal(err)
		}
		if err := db.Exec(`INSERT INTO product_variants (product_id, sku_code, enabled, sort) VALUES
			(?, 'ONLY-1', true, 1), (?, 'TIE-A', true, 1), (?, 'TIE-B', true, 1), (?, 'OFF-1', false, 1)`,
			single, tied, tied, disabled).Error; err != nil {
			t.Fatal(err)
		}
		for _, byID := range []bool{false, true} {
			var requested []string
			if byID {
				requested = []string{single, tied, disabled, empty}
			}
			got, err := svc.ProductSearchItems(ctx, pid, "同名选品", requested, 20)
			if err != nil || len(got) != 4 {
				t.Fatalf("按 id=%v 同名商品 %+v %v", byID, got, err)
			}
			for _, item := range got {
				want := ""
				if item.ID == single {
					want = "ONLY-1"
				}
				if item.SKU != want {
					t.Fatalf("按 id=%v 商品 %s 期望编码 %q，实际 %q", byID, item.ID, want, item.SKU)
				}
			}
		}
		rows, err := products.ResolveCollection(ctx, productcontract.CollectionSourceProduct, map[string]string{"ids": one})
		if err != nil || len(rows) != 1 || !slices.Contains([]any{`v-50%_\折-A`, `v-50%_\折-B`}, rows[0]["sku"]) {
			t.Fatalf("公开集合绑定仍应返回默认规格 %+v %v", rows, err)
		}
	})
	t.Run("批量回填不随商品数增加查询", func(t *testing.T) {
		probe := attachSQLCountProbe(t, db)
		read := func(n int) int {
			probe.reset()
			selected := append([]string{one, two}, ids[3:n+1]...)
			check(t, "", selected, 20, selected...)
			if probe.perProductDetailLookups() != 0 {
				t.Fatal("出现逐件商品查询")
			}
			return probe.total()
		}
		small, large := read(2), read(50)
		if large != small {
			t.Fatalf("选 2 件执行 %d 次，选 50 件执行 %d 次", small, large)
		}
		t.Logf("选 2 件和 50 件均执行 %d 次数据库操作", small)
	})
	t.Run("关联商品不能覆盖指定范围", func(t *testing.T) {
		if err := db.Exec("UPDATE products SET related_ids=jsonb_build_array(?::text,?::text) WHERE id=?", two, ids[5], ids[4]).Error; err != nil {
			t.Fatal(err)
		}
		got, err := products.ResolveCollection(ctx, productcontract.CollectionSourceProduct, map[string]string{"ids": one + "," + two, "relatedTo": ids[4]})
		if err != nil || len(got) != 1 || got[0]["id"] != two {
			t.Fatalf("取交集失败 %v %v", got, err)
		}
	})
	t.Run("公开目录指定商品仍按站点语言和投放资格分页", func(t *testing.T) {
		site := ensureDefaultTestSite(t, db, pid)
		another := uuid.NewString()
		if err := db.Exec("INSERT INTO sites (id,project_id,code,name,status,is_default) VALUES (?,?,'other','另一站点','active',false)", another, pid).Error; err != nil {
			t.Fatal(err)
		}
		for _, id := range []string{one, two, draft, ids[3]} {
			seedCatalogPublication(t, db, pid, "product", id, "detail", "zh-CN", "/p/"+id, "")
		}
		if err := db.Exec("UPDATE site_publish_targets SET enabled=false WHERE site_id=? AND entity_id=?", site, ids[3]).Error; err != nil {
			t.Fatal(err)
		}
		raw, err := json.Marshal(map[string]string{"ids": strings.Join([]string{ids[3], draft, foreign, ids[4], one, two}, ",")})
		if err != nil {
			t.Fatal(err)
		}
		for _, tc := range []struct {
			site, lang string
			page       int
			want       string
		}{
			{site, "zh-CN", 1, one}, {site, "zh-CN", 2, two}, {site, "en-US", 1, ""}, {another, "zh-CN", 1, ""},
		} {
			result, err := products.PublicCatalog(ctx, &productdto.PublicCatalogReq{ProjectID: pid, SiteID: tc.site, Filter: string(raw), Lang: tc.lang, Page: tc.page, PageSize: 1})
			if err != nil {
				t.Fatal(err)
			}
			if tc.want == "" {
				if len(result.Items) != 0 || result.Total != 0 {
					t.Fatalf("越界公开商品 %+v", result)
				}
			} else if len(result.Items) != 1 || result.Total != 2 || result.Items[0].ID != tc.want {
				t.Fatalf("公开目录分页错误 %+v", result)
			}
		}
	})
}
