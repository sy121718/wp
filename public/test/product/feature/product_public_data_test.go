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

	inventorycontract "go_wp/internal/module/inventory/contract"
	inventoryservice "go_wp/internal/module/inventory/service"
	productdto "go_wp/internal/module/product/dto"
	productenums "go_wp/internal/module/product/enums"
	producthttp "go_wp/internal/module/product/http"
	productservice "go_wp/internal/module/product/service"
	projectdto "go_wp/internal/module/project/dto"
	json "go_wp/pkg/jsonx"

	"go_wp/pkg/web"

	"github.com/google/uuid"
)

type productHosts map[string]projectdto.HostBinding

func (h productHosts) ResolveHost(host string) (projectdto.HostBinding, bool) {
	b, ok := h[host]
	return b, ok
}

type publicAvailability struct {
	inventorycontract.ProductStockPort
	seen    []string
	project string
}

func (p *publicAvailability) AvailableBySKU(_ context.Context, project string, ids []string) ([]*inventorycontract.SKUAvailability, error) {
	p.seen, p.project = ids, project
	result := make([]*inventorycontract.SKUAvailability, 0, len(ids))
	for _, id := range ids {
		result = append(result, &inventorycontract.SKUAvailability{SKUCode: id, Known: true})
	}
	return result, nil
}

func TestPublicVariantData(t *testing.T) {
	f := newDetailFixture(t)
	if f == nil {
		return
	}
	ctx := context.Background()
	productID := f.createProduct(t, "公开商品", "public-data", "", 129, 199)
	draftID := f.createProduct(t, "草稿商品", "draft-data", "", 99, 199)
	published := productenums.StatusPublished
	if _, err := f.products.Update(ctx, &productdto.UpdateReq{ID: productID, Status: &published}); err != nil {
		t.Fatal(err)
	}
	f.publish(t, productID, "/products/public-data")
	if err := f.db.Exec(
		`INSERT INTO site_publish_targets (project_id, site_id, entity_type, entity_id, enabled, revision, create_time, update_time) `+
			`VALUES (?, ?, 'product', ?, true, 1, now(), now()) `+
			`ON CONFLICT (site_id, entity_type, entity_id) DO UPDATE SET enabled = true, update_time = now()`,
		f.projectID, f.siteID, productID,
	).Error; err != nil {
		t.Fatalf("写入商品投放关系失败: %v", err)
	}
	product, err := f.products.Get(ctx, &productdto.GetReq{ID: productID, ProjectID: f.projectID})
	if err != nil {
		t.Fatal(err)
	}
	draft, err := f.products.Get(ctx, &productdto.GetReq{ID: draftID, ProjectID: f.projectID})
	if err != nil {
		t.Fatal(err)
	}
	id, draftVariant, missing := product.Variants[0].ID, draft.Variants[0].ID, uuid.NewString()
	stock := &publicAvailability{ProductStockPort: inventoryservice.NewService(f.db, f.projects, "", nil)}
	f.products.Link(productservice.ProductLinkDeps{Inventory: stock})
	engine := web.New(nil)
	hosts := productHosts{"example.com": {ProjectID: f.projectID, SiteID: f.siteID}}
	engine.Use(routers.HostScopeMiddleware(hosts))
	engine.Group("").Scene("product").JSON().GET("/api/site/product/variants", producthttp.NewProductPublicHandle(f.products).Variants)
	read := func(project, ids string, status int) []productdto.PublicVariantResp {
		t.Helper()
		rec := httptest.NewRecorder()
		q := url.Values{"projectId": {project}, "variantIds": {ids}, "prices": {"1"}, "currency": {"evil"}}
		engine.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/site/product/variants?"+q.Encode(), nil))
		if rec.Code != status || !strings.HasPrefix(rec.Header().Get("Content-Type"), "application/json") {
			t.Fatalf("状态/类型错误: %d %s", rec.Code, rec.Body.String())
		}
		for _, forbidden := range []string{"CostPrice", "costPrice", "<span", "以结算", "价格已更新"} {
			if strings.Contains(rec.Body.String(), forbidden) {
				t.Fatalf("数据接口泄露展示或内部字段 %q: %s", forbidden, rec.Body.String())
			}
		}
		var body struct {
			Code    int                            `json:"code"`
			Message string                         `json:"message"`
			Data    []productdto.PublicVariantResp `json:"data"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
			t.Fatal(err)
		}
		if status >= 400 && (body.Message == "" || strings.Contains(body.Message, "SQL")) {
			t.Fatalf("错误未归口: %s", rec.Body.String())
		}
		return body.Data
	}
	got := read(f.projectID, id+","+draftVariant+","+missing+","+id, 200)
	if len(got) != 3 || !got[0].Known || got[0].Price == nil || *got[0].Price != 12900 || got[0].Available == nil || *got[0].Available != 0 {
		t.Fatalf("公开商品事实错误: %+v", got)
	}
	if got[1].Known || got[1].Price != nil || got[1].Available != nil || got[2].Known {
		t.Fatalf("草稿/不存在应未知: %+v", got)
	}
	var wantCodes []string
	for _, line := range product.Variants[0].SKULines {
		wantCodes = append(wantCodes, line.SKUCode)
	}
	if !reflect.DeepEqual(stock.seen, wantCodes) || stock.project != f.projectID {
		t.Fatalf("库存查询必须只含公开商品且传工程: %+v %s", stock.seen, stock.project)
	}
	price := 149.0
	if _, err := f.products.UpdateVariant(ctx, &productdto.UpdateVariantReq{ID: id, Price: &price}); err != nil {
		t.Fatal(err)
	}
	if next := read(f.projectID, id, 200); len(next) != 1 || *next[0].Price != 14900 {
		t.Fatalf("改价应立即读到，不依赖重新构建: %+v", next)
	}
	other, err := f.projects.Create(ctx, &projectdto.CreateReq{Name: "公开接口隔离工程"})
	if err != nil {
		t.Fatal(err)
	}
	if spoof := read(other.ID, id, 200); len(spoof) != 1 || !spoof[0].Known {
		t.Fatal("不得用查询参数覆盖站点")
	}
	read("", id, 200)
	var site string
	if err := f.db.Table("sites").Select("id").Where("project_id=? AND is_default", other.ID).Scan(&site).Error; err != nil || site == "" {
		t.Fatalf("站点: %v", err)
	}
	hosts["example.com"] = projectdto.HostBinding{ProjectID: other.ID, SiteID: site}
	if cross := read(f.projectID, id, 200); len(cross) != 1 || cross[0].Known || cross[0].Price != nil || cross[0].Available != nil {
		t.Fatalf("跨工程不得返回事实: %+v", cross)
	}
	read(f.projectID, "not-a-uuid", 400)
	// 同工程双站隔离：未投放到站 B 的商品在站 B 请求必须返回 Known=false。
	siteB := uuid.NewString()
	if err := f.db.Exec(`INSERT INTO sites (id, project_id, code, name, status, is_default, create_time, update_time)
		VALUES (?, ?, 'site-b', '同工程站B', 'active', false, now(), now())`, siteB, f.projectID).Error; err != nil {
		t.Fatalf("建同工程第二站点失败: %v", err)
	}
	hosts["example.com"] = projectdto.HostBinding{ProjectID: f.projectID, SiteID: siteB}
	if crossSite := read(f.projectID, id, 200); len(crossSite) != 1 || crossSite[0].Known || crossSite[0].Price != nil || crossSite[0].Available != nil {
		t.Fatalf("同工程未投放站点不得返回变体事实: %+v", crossSite)
	}
	delete(hosts, "example.com")
	read(f.projectID, id, 404)
	hosts["example.com"] = projectdto.HostBinding{ProjectID: f.projectID, SiteID: f.siteID}
	read(f.projectID, strings.TrimSuffix(strings.Repeat(id+",", 101), ","), 400)
}
