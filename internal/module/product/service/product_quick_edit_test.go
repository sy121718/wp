package productservice

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	productdto "go_wp/internal/module/product/dto"
	"go_wp/pkg/binding"
	"go_wp/pkg/web/webtest"
)

func TestQuickEditPriceBinding(t *testing.T) {
	form := func(raw string) (*productdto.VariantQuickEditFormReq, error) {
		c := webtest.Context(nil, httptest.NewRecorder())
		r := httptest.NewRequest(http.MethodPost, "/", strings.NewReader("id=v&"+raw))
		r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		c.SetRequest(r)
		return binding.Form[productdto.VariantQuickEditFormReq](c)
	}
	for _, raw := range []string{"enabled=", "enabled=2", "enabled=1&enabled=0", "price=", "price=-1", "comparePrice=NaN", "price=Inf", "price=1,299", "comparePrice=5abc", "price=10-2", "price=1e400", "stockLimit=2.5", "manageStock=1&skuQty=-1"} {
		if _, err := form(raw); err == nil {
			t.Errorf("应拒绝 %s", raw)
		}
	}
	f, err := form("price=0&comparePrice=&manageStock=1&stockLimit=")
	if err != nil {
		t.Fatal(err)
	}
	req := quickVariantChanges(f, "operator")
	if req.OperatorID != "operator" || req.Price == nil || *req.Price != 0 || req.ComparePrice != nil || !req.ClearCompare || !req.ClearStockLimit {
		t.Fatalf("显式零和清空 %+v", req)
	}
	f, err = form("enabled=0")
	if err != nil {
		t.Fatal(err)
	}
	req = quickVariantChanges(f, "operator")
	if req.Enabled == nil || *req.Enabled || req.Price != nil || req.ComparePrice != nil || req.ClearCompare || req.Image != nil || req.ClearStockLimit {
		t.Fatalf("切换状态不应修改其他字段 %+v", req)
	}
	// BUG-152：manageStock=1 但表单未提交 stockLimit 与 image 时，不能清空既有可售上限与图片。
	f, err = form("manageStock=1&warehouseSku=SKU-1&skuQty=2")
	if err != nil {
		t.Fatal(err)
	}
	req = quickVariantChanges(f, "operator")
	if len(req.SKULines) != 1 || req.SKULines[0].SKUCode != "SKU-1" || req.SKULines[0].Qty != 2 || req.Image != nil || req.StockLimit != nil || req.ClearStockLimit {
		t.Fatalf("未提交 image/stockLimit 时不应清空既有值 %+v", req)
	}
	// manageStock=0 显式关闭库存管理时仍应清空上限。
	f, err = form("manageStock=0")
	if err != nil {
		t.Fatal(err)
	}
	req = quickVariantChanges(f, "operator")
	if !req.ClearStockLimit || req.SKULines == nil || len(req.SKULines) != 0 {
		t.Fatalf("关闭库存管理应清空 SKU 构成与上限 %+v", req)
	}
	f, err = form("manageStock=1&stockLimit=0&warehouseSku=S-2&image=")
	if err != nil {
		t.Fatal(err)
	}
	req = quickVariantChanges(f, "operator")
	if req.StockLimit == nil || *req.StockLimit != 0 || req.ClearStockLimit || req.Image == nil || *req.Image != "" || len(req.SKULines) != 1 || req.SKULines[0].Qty != 1 {
		t.Fatalf("显式零值、清空图片与默认数量异常 %+v", req)
	}
}
