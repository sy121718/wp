package feature

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync/atomic"
	"testing"

	"go_wp/pkg/web"
	"gorm.io/gorm"

	"go_wp/pkg/i18n"

	correctionservice "go_wp/internal/module/correction/service"
	fxservice "go_wp/internal/module/fx/service"
	inventorycontract "go_wp/internal/module/inventory/contract"
	inventorydto "go_wp/internal/module/inventory/dto"
	inventoryservice "go_wp/internal/module/inventory/service"
	mediarender "go_wp/internal/module/media/render"
	mediaservice "go_wp/internal/module/media/service"
	productdto "go_wp/internal/module/product/dto"
	productservice "go_wp/internal/module/product/service"
	projectdto "go_wp/internal/module/project/dto"
	projectservice "go_wp/internal/module/project/service"
	purchasecontract "go_wp/internal/module/purchase/contract"
	purchaseservice "go_wp/internal/module/purchase/service"

	"go_wp/public/test/support"
)

var slugSeq atomic.Int64

type purchaseFixture struct {
	purchase  *purchaseservice.Service
	inventory *inventoryservice.Service
	products  *productservice.Service
	db        *gorm.DB
	projects  *projectservice.Service
	projectID string
}

func newPurchaseFixture(t *testing.T) *purchaseFixture {
	t.Helper()
	db := support.NewMigratedPGTestDB(t)
	if db == nil {
		return nil
	}
	support.ApplySchema(t, db)
	// 失败区文案只从词库取词：把本用例库里的词条灌进缓存，不读会漂移的全局库。
	var rows []struct {
		ItemKey string `gorm:"column:item_key"`
		Lang    string
		Value   string `gorm:"column:value"`
	}
	if err := db.Table("sys_i18n").Select("item_key, lang, item_value AS value").Where("status = ?", 1).Scan(&rows).Error; err != nil {
		t.Fatalf("读取词条失败: %v", err)
	}
	words := make(map[string]map[string]string, len(rows))
	for _, r := range rows {
		if words[r.ItemKey] == nil {
			words[r.ItemKey] = map[string]string{}
		}
		words[r.ItemKey][r.Lang] = r.Value
	}
	i18n.InjectForTest(words, nil)
	projects := projectservice.NewService(db)
	project, err := projects.Create(context.Background(), &projectdto.CreateReq{Name: "采购测试工程"})
	if err != nil {
		t.Fatalf("创建测试工程失败: %v", err)
	}
	inv := inventoryservice.NewService(db, projects, "", nil)
	products := productservice.NewService(db, projects, stubMasterDataChanges{}, nil)
	products.Link(productservice.ProductLinkDeps{Inventory: inv})
	inv.Link(inventoryservice.InventoryLinkDeps{VariantWarehouseStocks: products})

	purchase := purchaseservice.NewService(db, projects, inv, nil)
	purchase.Link(purchaseservice.PurchaseLinkDeps{
		FX:          fxservice.NewService(fxservice.Deps{DB: db, Projects: projects}),
		Corrections: correctionservice.NewService(db),
		Media:       mediaservice.NewService(db, mediarender.Renderer{}),
	})
	return &purchaseFixture{
		purchase: purchase, inventory: inv, products: products,
		db: db, projects: projects, projectID: project.ID,
	}
}

// newVoucherOptionalFixture 为不涉及附件的收货场景显式关闭凭证要求。
func newVoucherOptionalFixture(t *testing.T) *purchaseFixture {
	t.Helper()
	f := newPurchaseFixture(t)
	if f == nil {
		return nil
	}
	ctx := context.Background()
	ps, err := f.purchase.GetPurchaseSettings(ctx, f.projectID)
	if err != nil {
		t.Fatal(err)
	}
	ps.RequireReceiptVoucher = false
	if err := f.purchase.SavePurchaseSettings(ctx, f.projectID, ps, "1", "tester"); err != nil {
		t.Fatal(err)
	}
	return f
}

func assertInventoryJump(t *testing.T, rec *httptest.ResponseRecorder, state string, wants ...string) {
	t.Helper()
	if state == "ok" {
		if rec.Code != http.StatusOK {
			t.Fatalf("成功应为 200，实际 %d：%s", rec.Code, rec.Body.String())
		}
		if loc := rec.Header().Get("Location"); loc != "" {
			t.Fatalf("成功不该给 Location（导航在前端），实际 %q", loc)
		}
		if nav := rec.Header().Get("HX-Redirect"); nav != "" {
			t.Fatalf("成功不该给 HX-Redirect（导航在前端），实际 %q", nav)
		}
		if rec.Header().Get("X-UI-Action") != "1" {
			t.Fatalf("成功响应缺少 X-UI-Action: 1：%s", rec.Body.String())
		}
		if ct := rec.Header().Get("Content-Type"); !strings.Contains(ct, "application/json") {
			t.Fatalf("成功响应 Content-Type = %q，want application/json", ct)
		}
		if !strings.Contains(rec.Body.String(), `"code":200`) {
			t.Fatalf("成功响应缺少 code=200：%s", rec.Body.String())
		}
		return
	}
	if rec.Code < 400 || rec.Code >= 500 {
		t.Fatalf("失败应为 4xx，实际 %d：%s", rec.Code, rec.Body.String())
	}
	if rec.Header().Get("X-UI-Action") != "1" {
		t.Fatalf("失败响应缺少 X-UI-Action: 1：%s", rec.Body.String())
	}
	if ct := rec.Header().Get("Content-Type"); !strings.Contains(ct, "application/json") {
		t.Fatalf("失败响应 Content-Type = %q，want application/json", ct)
	}
	body := rec.Body.String()
	for _, want := range wants {
		if !strings.Contains(body, want) {
			t.Errorf("响应缺少 %q：%s", want, body)
		}
	}
}

func templateRoot() string {
	return "../../../../internal/templates"
}

func httptestGet(engine *web.Router, path string) *httptest.ResponseRecorder {
	rec := httptest.NewRecorder()
	engine.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
	return rec
}

func postForm(engine *web.Router, path string, form url.Values) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodPost, path, strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	rec := httptest.NewRecorder()
	engine.ServeHTTP(rec, req)
	return rec
}

var (
	_ inventorycontract.ProductStockPort = (*inventoryservice.Service)(nil)
	_ inventorycontract.BatchStockWriter = (*inventoryservice.Service)(nil)
	_ purchasecontract.PurchaseService   = (*purchaseservice.Service)(nil)
)

func bareSKU(code, warehouseCode string) string {
	return productservice.StripWarehousePrefix(code, warehouseCode)
}

func countMovements(t *testing.T, f *purchaseFixture, variantID string) int {
	t.Helper()
	var n int
	if err := f.db.Raw("SELECT COUNT(*) FROM inventory_stock_movements WHERE variant_id = ?", variantID).Scan(&n).Error; err != nil {
		t.Fatalf("统计流水失败: %v", err)
	}
	return n
}

func trueSourceTotal(t *testing.T, f *purchaseFixture, variantID string) int {
	t.Helper()
	var total int
	if err := f.db.Raw("SELECT COALESCE(SUM(quantity),0) FROM inventory_stocks WHERE variant_id = ?",
		variantID).Scan(&total).Error; err != nil {
		t.Fatalf("读真源汇总失败: %v", err)
	}
	return total
}

func (f *purchaseFixture) createWarehouse(t *testing.T, code, name string, isDefault bool) *inventorydto.WarehouseResp {
	t.Helper()
	w, err := f.inventory.CreateWarehouse(context.Background(), &inventorydto.CreateWarehouseReq{
		ProjectID: f.projectID, Code: code, Name: name, IsDefault: isDefault,
	})
	if err != nil {
		t.Fatalf("建仓 %s 失败: %v", code, err)
	}
	return w
}

func mustAttachmentID(t *testing.T, db *gorm.DB) int64 {
	t.Helper()
	var id int64
	if err := db.Raw("INSERT INTO sys_attachment (file_name, file_path, file_size, file_type, mime_type) " +
		"VALUES ('v.jpg', '/storage/v.jpg', 1, 'image', 'image/jpeg') RETURNING id").Scan(&id).Error; err != nil {
		t.Fatalf("建收货凭证失败: %v", err)
	}
	return id
}

func (f *purchaseFixture) stockQty(t *testing.T, variantID, warehouseID string) int {
	t.Helper()
	var qty int
	if err := f.db.Raw("SELECT quantity FROM inventory_stocks WHERE variant_id = ? AND warehouse_id = ?",
		variantID, warehouseID).Scan(&qty).Error; err != nil {
		t.Fatalf("读库存真源失败: %v", err)
	}
	return qty
}

func mustProduct(t *testing.T, f *purchaseFixture, name string) *productdto.ProductResp {
	t.Helper()
	slug := fmt.Sprintf("%s-%d", strings.ToLower(name), slugSeq.Add(1))
	p, err := f.products.Create(context.Background(), &productdto.CreateReq{
		ProjectID: f.projectID, Name: name, Slug: slug,
	})
	if err != nil {
		t.Fatalf("建商品 %s 失败: %v", name, err)
	}
	return p
}

func (f *purchaseFixture) firstVariant(t *testing.T, productID string) *productdto.VariantResp {
	t.Helper()
	detail, err := f.products.Get(context.Background(), &productdto.GetReq{ID: productID, ProjectID: f.projectID})
	if err != nil {
		t.Fatalf("读商品失败: %v", err)
	}
	if len(detail.Variants) == 0 {
		t.Fatalf("商品 %s 没有任何变体", productID)
	}
	return detail.Variants[0]
}
