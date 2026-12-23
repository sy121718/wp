package feature

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/xuri/excelize/v2"
	orderdto "go_wp/internal/module/order/dto"
	orderhttp "go_wp/internal/module/order/inbound/http"
	json "go_wp/pkg/jsonx"
	"go_wp/pkg/web"
)

func TestOrderExportCompletePages(t *testing.T) {
	f := newOrderFixture(t)
	rows := make([]map[string]any, 400)
	for i := range rows {
		rows[i] = map[string]any{"project_id": f.projectID, "order_no": fmt.Sprintf("ORD-%04d", i), "status": []string{"paid", "pending"}[i%2]}
	}
	if err := f.db.Table("orders").Create(&rows).Error; err != nil {
		t.Fatal(err)
	}
	h := orderhttp.NewHandle(f.orders, orderhttp.OrderPagePorts{Projects: f.projects})
	e := web.New(nil)
	e.GET("/admin/orders/export", h.OrdersExport)
	get := func(query string) *httptest.ResponseRecorder {
		rec := httptest.NewRecorder()
		e.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/admin/orders/export?project="+f.projectID+"&fields=orderNo&"+query, nil))
		if rec.Code != 200 {
			t.Fatalf("导出失败 %d %.140s", rec.Code, rec.Body.String())
		}
		return rec
	}
	var got []struct {
		OrderNo string `json:"orderNo"`
	}
	if err := json.Unmarshal(get("format=json").Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	seen := make(map[string]bool)
	for _, o := range got {
		seen[o.OrderNo] = true
	}
	if len(got) != 400 || len(seen) != 400 {
		t.Fatalf("导出 %d 行，去重后 %d 行", len(got), len(seen))
	}
	book, err := excelize.OpenReader(get("format=xlsx&status=paid").Body)
	if err != nil {
		t.Fatal(err)
	}
	defer book.Close()
	data, err := book.GetRows("订单")
	if err != nil || len(data) != 201 {
		t.Fatalf("应导出 200 行和表头，实际 %d %v", len(data), err)
	}
}

func TestOrderExportSelectedIDs(t *testing.T) {
	f := newOrderFixture(t)
	_, v := f.addProduct(t, "导出测试", 1.75, 10)
	order, err := f.orders.CreateOrder(t.Context(), f.createBaseReq(v, 2))
	if err != nil {
		t.Fatal(err)
	}
	f.payOrder(t, order.ID)
	item := f.orderItemIDs(t, order.ID)[0]
	_, err = f.orders.ShipOrder(t.Context(), &orderdto.ShipOrderReq{ProjectID: f.projectID, OrderID: order.ID, Lines: []orderdto.ShipLineReq{{OrderItemID: item, Quantity: 1}}})
	if err != nil {
		t.Fatal(err)
	}
	h := orderhttp.NewHandle(f.orders, orderhttp.OrderPagePorts{Projects: f.projects})
	e := web.New(nil)
	e.GET("/admin/orders/export", h.OrdersExport)
	get := func(ids string) *httptest.ResponseRecorder {
		rec := httptest.NewRecorder()
		e.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/admin/orders/export?project="+f.projectID+"&fields=id,itemQty,shippedQty,subtotal&format=json&ids="+ids, nil))
		return rec
	}
	valid := fmt.Sprint(order.ID)
	for _, ids := range []string{"", "0", "abc", "9223372036854775808", valid + ",", valid + "&ids=bad"} {
		rec := get(ids)
		if rec.Code != 400 || rec.Header().Get("Content-Disposition") != "" {
			t.Fatalf("非法选中 %q 仍可导出或响应不符 %d %.120s", ids, rec.Code, rec.Body.String())
		}
	}
	rec := get(valid + ",9999999&ids=" + valid)
	var rows []struct {
		ID                  uint64
		ItemQty, ShippedQty int
		Subtotal            float64
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &rows); err != nil || len(rows) != 1 || rows[0].ID != order.ID || rows[0].ItemQty != 2 || rows[0].ShippedQty != 1 || rows[0].Subtotal != 3.5 {
		t.Fatalf("导出金额或件数不符 %.200s %v", rec.Body.String(), err)
	}
}
