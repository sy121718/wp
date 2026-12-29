package feature

import (
	"context"
	"fmt"
	"net/http/httptest"
	"net/url"
	"reflect"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	productdto "go_wp/internal/module/product/dto"
	productenums "go_wp/internal/module/product/enums"
	productservice "go_wp/internal/module/product/service"
)

func TestProductListAndSeoIndexKeepAllRowsWhenSortAndTimeTie(t *testing.T) {
	f := newAttrFixture(t)
	if f == nil {
		return
	}
	const count = 205
	ids := make([]string, count)
	for i := range ids {
		ids[i] = uuid.NewString()
	}
	sort.Strings(ids)
	createdAt := time.Date(2026, time.October, 29, 0, 0, 0, 0, time.UTC)
	rows := make([]map[string]any, 0, count)

	for i := len(ids) - 1; i >= 0; i-- {
		rows = append(rows, map[string]any{
			"id": ids[i], "project_id": f.projectID, "name": fmt.Sprintf("同批商品 %03d", i),
			"slug": fmt.Sprintf("same-batch-%03d", i), "status": productenums.StatusPublished,
			"sort": 0, "create_time": createdAt, "update_time": createdAt,
		})
	}
	if err := f.db.Table("products").Create(&rows).Error; err != nil {
		t.Fatalf("准备同排序同时间商品失败：%v", err)
	}

	ctx := context.Background()
	got := make([]string, 0, count)
	for page, wantSize := range []int{100, 100, 5} {
		list, err := f.svc.List(ctx, &productdto.ListReq{ProjectID: f.projectID, Status: productenums.StatusPublished, Page: page + 1, Size: 100})
		if err != nil {
			t.Fatalf("读取第 %d 页失败：%v", page+1, err)
		}
		if len(list) != wantSize {
			t.Fatalf("第 %d 页长度=%d，期望 %d", page+1, len(list), wantSize)
		}
		for _, item := range list {
			got = append(got, item.ID)
		}
	}
	if !reflect.DeepEqual(got, ids) {
		t.Fatalf("分页拼接必须等于按唯一尾键排序的全集，不能重复或漏行：got=%v want=%v", got, ids)
	}

	index, _, err := productservice.SeoTitleIndex(ctx, f.svc, productservice.SeoTitleExtraSources{}, f.projectID)
	if err != nil {
		t.Fatalf("构造完整 SEO 标题索引失败：%v", err)
	}
	indexed := make([]string, 0, len(index))
	for _, entry := range index {
		if entry.Kind == "product" {
			indexed = append(indexed, entry.ID)
		}
	}
	if !reflect.DeepEqual(indexed, ids) {
		t.Fatalf("SEO 全量翻页必须覆盖同一商品全集：got=%v want=%v", indexed, ids)
	}
}

func TestProductListPriceSortBeforePaging(t *testing.T) {
	engine, f := newTaxonomyPageEngine(t)
	if engine == nil {
		return
	}
	ids := []string{}
	for i, amount := range []float64{35.5, 9.99, 99, 9.99, 0} {
		item, err := f.svc.Create(t.Context(), &productdto.CreateReq{ProjectID: f.projectID, Name: fmt.Sprintf("价格验证%d", i), DefaultPrice: &amount})
		if err != nil {
			t.Fatal(err)
		}
		ids = append(ids, item.ID)
	}
	// 完整结果集里还有更便宜的商品，限定可见范围后不能参与排序或总数。
	ties := []string{ids[1], ids[3]}
	sort.Strings(ties)
	for order, want := range map[string][]string{
		"priceAsc":  {ties[0], ties[1], ids[0], ids[2]},
		"priceDesc": {ids[2], ids[0], ties[0], ties[1]},
	} {
		var all []string
		for page := 1; page <= 2; page++ {
			result, err := f.svc.QueryProducts(t.Context(), &productdto.ListReq{ProjectID: f.projectID, IDs: ids[:4], Page: page, Size: 2, Sort: order})
			if err != nil {
				t.Fatal(err)
			}
			if result.Total != 4 || len(result.Items) != 2 {
				t.Fatalf("%s 第%d页总数 %d，返回 %d", order, page, result.Total, len(result.Items))
			}
			for _, row := range result.Items {
				all = append(all, row.ID)
			}
		}
		if !reflect.DeepEqual(all, want) {
			t.Fatalf("%s 排序错误 %v，期望 %v", order, all, want)
		}
	}
	target := "/admin/products?project=" + f.projectID + "&sort=priceDesc&keyword=" + url.QueryEscape("价格验证") + "&status=draft&status=published&page=2"
	body := getWholePage(t, engine, target)
	if !strings.Contains(body, `data-filter-total="5"`) || strings.Index(body, "价格验证2") < 0 || strings.Index(body, "价格验证2") >= strings.Index(body, "价格验证4") {
		t.Fatal("商品页未按价格降序呈现匹配结果和总数")
	}
	var link string
	for n := range productDOM(t, body).Descendants() {
		if n.Data != "a" {
			continue
		}
		a := productAttrs(n)
		if _, ok := a["data-price-toggle"]; ok {
			link = a["href"]
			break
		}
	}
	u, err := url.Parse(link)
	if err != nil {
		t.Fatal(err)
	}
	q := u.Query()
	if u.Path != "/admin/products" || q.Get("project") != f.projectID || q.Get("keyword") != "价格验证" || !reflect.DeepEqual(q["status"], []string{"draft", "published"}) || q.Get("sort") != "priceAsc" || q.Has("page") {
		t.Fatalf("价格切换应保留范围和多值条件并回到第一页，得到 %q", link)
	}
	rec := httptest.NewRecorder()
	engine.ServeHTTP(rec, httptest.NewRequest("GET", "/admin/products?project="+f.projectID+"&sort=unknown", nil))
	if rec.Code != 400 {
		t.Fatalf("非法排序应拒绝，得到 %d", rec.Code)
	}
}
