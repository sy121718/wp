package feature

import (
	"context"
	"go_wp/internal/routers"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	productdto "go_wp/internal/module/product/dto"
	productenums "go_wp/internal/module/product/enums"
	producthttp "go_wp/internal/module/product/inbound/http"
	projectdto "go_wp/internal/module/project/dto"
	json "go_wp/pkg/jsonx"

	"github.com/google/uuid"
	"go_wp/pkg/web"
)

func TestPublicProductOptionsOnlyExposesEnabledFacts(t *testing.T) {
	f := newDetailFixture(t)
	if f == nil {
		return
	}
	ctx := context.Background()
	id := f.createProduct(t, "设计杯", "options-cup", "", 29.95, 39.95)
	draft := f.createProduct(t, "未发布杯", "options-draft", "", 10, 20)
	published := productenums.StatusPublished
	if _, err := f.products.Update(ctx, &productdto.UpdateReq{ID: id, Status: &published}); err != nil {
		t.Fatal(err)
	}
	f.publish(t, id, "/products/options-cup")
	if err := f.db.Exec(
		`INSERT INTO site_publish_targets (project_id, site_id, entity_type, entity_id, enabled, revision, create_time, update_time) `+
			`VALUES (?, ?, 'product', ?, true, 1, now(), now()) `+
			`ON CONFLICT (site_id, entity_type, entity_id) DO UPDATE SET enabled = true, update_time = now()`,
		f.projectID, f.siteID, id,
	).Error; err != nil {
		t.Fatalf("写入商品投放关系失败: %v", err)
	}
	product, err := f.products.Get(ctx, &productdto.GetReq{ID: id, ProjectID: f.projectID})
	if err != nil {
		t.Fatal(err)
	}
	disabled := false
	if _, err = f.products.UpdateVariant(ctx, &productdto.UpdateVariantReq{ID: product.Variants[1].ID, Enabled: &disabled}); err != nil {
		t.Fatal(err)
	}
	engine := web.New(nil)
	hosts := productHosts{"example.com": {ProjectID: f.projectID, SiteID: f.siteID}}
	engine.Use(routers.HostScopeMiddleware(hosts))
	engine.Group("").Scene("product").JSON().GET("/api/site/product/options", producthttp.NewProductPublicHandle(f.products, f.products, f.products).Get)
	read := func(project, productID string, status int) *productdto.PublicProductOptionsResp {
		t.Helper()
		rec := httptest.NewRecorder()
		q := url.Values{"projectId": {project}, "productId": {productID}}
		engine.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/site/product/options?"+q.Encode(), nil))
		if rec.Code != status {
			t.Fatalf("状态错误 %d: %s", rec.Code, rec.Body.String())
		}
		for _, key := range []string{"costPrice", "CostPrice", "barcode", "<form", "priceLabel"} {
			if strings.Contains(rec.Body.String(), key) {
				t.Fatalf("泄露内部或展示字段 %q: %s", key, rec.Body.String())
			}
		}
		var body struct {
			Message string                               `json:"message"`
			Data    *productdto.PublicProductOptionsResp `json:"data"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
			t.Fatal(err)
		}
		if status >= 400 && (body.Message == "" || strings.Contains(body.Message, "SQL")) {
			t.Fatalf("错误未归口: %s", rec.Body.String())
		}
		return body.Data
	}
	data := read(f.projectID, id, 200)
	if data.ID != id || data.Name != "设计杯" || len(data.Variants) != 1 || data.Variants[0].ID != product.Variants[0].ID || data.Variants[0].Price != 2995 {
		t.Fatalf("公开规格事实错误: %+v", data)
	}
	read(f.projectID, draft, 404)
	read(uuid.NewString(), id, 200)
	// 同工程双站隔离：未投放到站 B 的商品在站 B 查 options 必须返回 404。
	siteB := uuid.NewString()
	if err := f.db.Exec(`INSERT INTO sites (id, project_id, code, name, status, is_default, create_time, update_time)
		VALUES (?, ?, 'site-b-opt', '同工程站B', 'active', false, now(), now())`, siteB, f.projectID).Error; err != nil {
		t.Fatalf("建同工程第二站点失败: %v", err)
	}
	hosts["example.com"] = projectdto.HostBinding{ProjectID: f.projectID, SiteID: siteB}
	read(f.projectID, id, 404)
	hosts["example.com"] = projectdto.HostBinding{ProjectID: f.projectID, SiteID: f.siteID}
	read(f.projectID, "bad", 400)
}
