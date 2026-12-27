package carthttp

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	cartcontract "go_wp/internal/module/cart/contract"
	cartdto "go_wp/internal/module/cart/dto"
	json "go_wp/pkg/jsonx"

	"go_wp/pkg/view"
	"go_wp/pkg/web"
)

type zeroPriceCartReader struct{ cartcontract.CartService }

func (zeroPriceCartReader) View(context.Context, *cartdto.CartViewReq) (*cartdto.CartSnapshot, error) {
	return &cartdto.CartSnapshot{Items: []*cartdto.CartItem{{LineID: "line", State: "purchasable", PriceValid: true, CanDelete: true, CanChangeQuantity: true, VariantID: "sku", Quantity: 1, MaxQuantity: 99}}, LineCount: 1, ItemCount: 1, Currency: "CNY"}, nil
}

func TestCartSnapshotHTTPKeepsUnknownStockAndZeroPrice(t *testing.T) {
	engine := web.New(nil)
	view.InstallOnRouter(engine)
	engine.Scene("cart").JSON().GET("/cart", NewCartPublicHandle(zeroPriceCartReader{}).View)
	rec := httptest.NewRecorder()
	engine.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/cart?projectId=00000000-0000-4000-8000-000000000001", nil))
	var got struct {
		Data map[string]json.RawMessage `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &got); rec.Code != http.StatusOK || err != nil {
		t.Fatalf("快照响应状态 %d，错误 %v：%s", rec.Code, err, rec.Body)
	}
	var items []map[string]json.RawMessage
	if err := json.Unmarshal(got.Data["items"], &items); err != nil || len(items) != 1 {
		t.Fatalf("购物车条目应为数组：%s", got.Data["items"])
	}
	if string(got.Data["total"]) != "0" || string(got.Data["empty"]) != "false" || string(items[0]["available"]) != "null" || string(items[0]["unitPrice"]) != "0" || string(items[0]["state"]) != `"purchasable"` || string(items[0]["priceValid"]) != "true" || string(items[0]["availabilityKnown"]) != "false" {
		t.Fatalf("零值或未知库存被省略或改变：%s", rec.Body)
	}
}
