package productdto

import (
	"math"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"go_wp/pkg/binding"
	"go_wp/pkg/web/webtest"
)

func TestPriceAndWeightRanges(t *testing.T) {
	for _, n := range []float64{-1, math.NaN(), math.Inf(1), math.Inf(-1), PriceMax + 1, 0, 1} {
		for _, r := range []binding.Validator{
			&CreateReq{DefaultPrice: &n}, &UpdateReq{DefaultPrice: &n}, &CreateReq{Weight: &n}, &UpdateReq{Weight: &n},
			&CreateVariantReq{Price: &n}, &UpdateVariantReq{Price: &n}, &CreateVariantReq{ComparePrice: &n}, &UpdateVariantReq{ComparePrice: &n},
			&SaveVariantListReq{Rows: []VariantWriteRowReq{{}, {Price: &n}}}, &BulkVariantPriceReq{Price: n},
		} {
			if (r.Validate() == nil) != (n == 0 || n == 1) {
				t.Errorf("%T 对 %v 的校验错误", r, n)
			}
		}
	}
	if err := (&UpdateReq{ClearWeight: true, ClearDefaultPrice: true}).Validate(); err != nil {
		t.Fatal(err)
	}
}

func TestQuickEditPriceBinding(t *testing.T) {
	form := func(raw string) (*VariantQuickEditFormReq, error) {
		c := webtest.Context(nil, httptest.NewRecorder())
		r := httptest.NewRequest(http.MethodPost, "/", strings.NewReader("id=v&"+raw))
		r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		c.SetRequest(r)
		return binding.Form[VariantQuickEditFormReq](c)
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
	req := f.ToReq()
	if req.Price == nil || *req.Price != 0 || req.ComparePrice != nil || !req.ClearCompare || !req.ClearStockLimit {
		t.Fatalf("显式零和清空 %+v", req)
	}
	f, err = form("enabled=0")
	if err != nil {
		t.Fatal(err)
	}
	req = f.ToReq()
	if req.Enabled == nil || *req.Enabled || req.Price != nil || req.ComparePrice != nil || req.ClearCompare || req.Image != nil || req.ClearStockLimit {
		t.Fatalf("切换状态不应修改其他字段 %+v", req)
	}
	// BUG-152：manageStock=1 但表单未提交 stockLimit 与 image 时，不能清空既有可售上限与图片。
	f, err = form("manageStock=1&warehouseSku=SKU-1&skuQty=2")
	if err != nil {
		t.Fatal(err)
	}
	req = f.ToReq()
	if req.Image != nil || req.StockLimit != nil || req.ClearStockLimit {
		t.Fatalf("未提交 image/stockLimit 时不应清空既有值 %+v", req)
	}
	// manageStock=0 显式关闭库存管理时仍应清空上限。
	f, err = form("manageStock=0")
	if err != nil {
		t.Fatal(err)
	}
	req = f.ToReq()
	if !req.ClearStockLimit || req.SKULines == nil || len(req.SKULines) != 0 {
		t.Fatalf("关闭库存管理应清空 SKU 构成与上限 %+v", req)
	}
}
