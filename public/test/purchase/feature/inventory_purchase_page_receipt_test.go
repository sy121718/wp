package feature

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	purchasedto "go_wp/internal/module/purchase/dto"
	purchaseenums "go_wp/internal/module/purchase/enums"
)

// receiptPage 取采购单的登记入库独立页（列表页不再挂收货抽屉）。
func receiptPage(t *testing.T, engine interface {
	ServeHTTP(w http.ResponseWriter, r *http.Request)
}, projectID, orderID string) string {
	t.Helper()
	rec := httptest.NewRecorder()
	engine.ServeHTTP(rec, httptest.NewRequest(http.MethodGet,
		"/admin/inventory/purchases/receipt?project="+projectID+"&id="+orderID, nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("登记入库页应 200，实际 %d", rec.Code)
	}
	return rec.Body.String()
}

func countIn(haystack, needle string) int {
	return strings.Count(haystack, needle)
}

func TestPurchaseReceiptDrawerPerLine(t *testing.T) {
	engine, f := newPurchasePageEngine(t)
	if engine == nil {
		return
	}
	wh, ext, _, p, v := seedPurchasePage(t, f)

	p2 := mustProduct(t, f, "Hoodie")
	v2 := f.firstVariant(t, p2.ID)
	order := mustPurchaseOrder(t, f, "PO-DRAWER-1", ext.ID, wh.ID, []purchasedto.PurchaseLineReq{
		purchaseLine(p, v, 5, 2),
		purchaseLine(p2, v2, 4, 3),
	})

	mustReceiveLine(t, f, order.ID, order.Lines[0].ID, 5, "DRAWER-RECV-1")

	drawer := receiptPage(t, engine, f.projectID, order.ID)

	if got := countIn(drawer, "hx-post=\"/admin/inventory/purchases/receipt?"); got != 1 {
		t.Fatalf("收货抽屉应只有 1 个提交表单，实际 %d 个", got)
	}

	if got := countIn(drawer, "name=\"lineId\""); got != 1 || !strings.Contains(drawer, `name="lineId" value="`+order.Lines[1].ID+`"`) || countIn(drawer, `name="unitPrice"`) != 1 {
		t.Fatalf("应仅提交未收满行号和价格，实际 %d 个", got)
	}
	if got := countIn(drawer, "name=\"quantity\""); got != 1 {
		t.Fatalf("只有未收满的行给数量输入，实际 %d 个", got)
	}

	if !strings.Contains(drawer, "name=\"quantity\" value=\"4\"") {
		t.Fatalf("数量输入的默认值应为剩余量 4，抽屉片段：%s", drawer)
	}
	if !strings.Contains(drawer, "max=\"4\"") {
		t.Fatalf("数量输入的上限应为剩余量 4")
	}

	if !strings.Contains(drawer, "已收满") {
		t.Fatalf("已收满的行应显示「已收满」而不是输入框")
	}
	rec := postForm(engine, "/admin/inventory/purchases/receipt", url.Values{
		"projectId": {f.projectID}, "orderId": {order.ID}, "requestId": {"DRAWER-RECV-2"},
		"lineId": {order.Lines[1].ID}, "quantity": {"4"}, "unitPrice": {"3.5"},
	})
	assertInventoryJump(t, rec, "ok")
	if first, second := lineReceivedIn(t, f, order.Lines[0].ID), lineReceivedIn(t, f, order.Lines[1].ID); first != 5 || second != 4 {
		t.Fatalf("二次收货错行，第一行 %d，第二行 %d", first, second)
	}
	if cost := stockCostOfSKU(t, f, bareSKU(v2.SKUCode, wh.Code), wh.ID); cost == nil || *cost != 3.5 {
		t.Fatal("到货价没有应用到第二个 SKU")
	}
}

func TestPurchaseReceiptFormMultiLineSubmit(t *testing.T) {
	engine, f := newPurchasePageEngine(t)
	if engine == nil {
		return
	}
	wh, ext, _, p, v := seedPurchasePage(t, f)
	p2 := mustProduct(t, f, "Hoodie")
	v2 := f.firstVariant(t, p2.ID)
	order := mustPurchaseOrder(t, f, "PO-FORM-2", ext.ID, wh.ID, []purchasedto.PurchaseLineReq{
		purchaseLine(p, v, 5, 2),
		purchaseLine(p2, v2, 4, 3),
	})

	rec := postForm(engine, "/admin/inventory/purchases/receipt", url.Values{
		"csrf_token": {"test-csrf"}, "projectId": {f.projectID}, "orderId": {order.ID},
		"requestId": {"PAGE-ML-1"},
		"unitPrice": {"", ""},
		"lineId":    {order.Lines[0].ID, order.Lines[1].ID},
		"quantity":  {"2", "4"},
	})
	assertInventoryJump(t, rec, "ok")

	if got := lineReceivedIn(t, f, order.Lines[0].ID); got != 2 {
		t.Fatalf("第 1 行按填的 2 件落库，实际 %d", got)
	}
	if got := lineReceivedIn(t, f, order.Lines[1].ID); got != 4 {
		t.Fatalf("第 2 行按默认 4 件落库，实际 %d", got)
	}
	if got := f.stockQty(t, v.ID, wh.ID); got != 2 {
		t.Fatalf("变体 1 库存应为 2，实际 %d", got)
	}
	if got := f.stockQty(t, v2.ID, wh.ID); got != 4 {
		t.Fatalf("变体 2 库存应为 4，实际 %d", got)
	}
	if got := purchaseStatusIn(t, f, order.ID); got != purchaseenums.PurchaseStatusPartial {
		t.Fatalf("第 1 行还差货，状态应为 partial，实际 %q", got)
	}
	if got := orderReceiptCount(t, f, order.ID); got != 1 {
		t.Fatalf("整单一次提交应只产生一张入库单，实际 %d", got)
	}

	rec = postForm(engine, "/admin/inventory/purchases/receipt", url.Values{
		"csrf_token": {"test-csrf"}, "projectId": {f.projectID}, "orderId": {order.ID},
		"requestId": {"PAGE-ML-1"},
		"unitPrice": {"", ""},
		"lineId":    {order.Lines[0].ID, order.Lines[1].ID},
		"quantity":  {"2", "4"},
	})
	assertInventoryJump(t, rec, "ok")
	if got := f.stockQty(t, v2.ID, wh.ID); got != 4 {
		t.Fatalf("重复提交不该二次加库存，实际 %d", got)
	}
	if got := orderReceiptCount(t, f, order.ID); got != 1 {
		t.Fatalf("重复提交不该产生第二张入库单，实际 %d", got)
	}
}

func TestPurchaseReceiptFormSkipsZeroLines(t *testing.T) {
	engine, f := newPurchasePageEngine(t)
	if engine == nil {
		return
	}
	wh, ext, _, p, v := seedPurchasePage(t, f)
	order := mustPurchaseOrder(t, f, "PO-FORM-3", ext.ID, wh.ID,
		[]purchasedto.PurchaseLineReq{purchaseLine(p, v, 5, 2)})

	rec := postForm(engine, "/admin/inventory/purchases/receipt", url.Values{
		"csrf_token": {"test-csrf"}, "projectId": {f.projectID}, "orderId": {order.ID},
		"requestId": {"PAGE-ZERO-1"},
		"unitPrice": {""},
		"lineId":    {order.Lines[0].ID},
		"quantity":  {"0"},
	})

	assertInventoryJump(t, rec, "err", "入库清单不能为空")
	if got := f.stockQty(t, v.ID, wh.ID); got != 0 {
		t.Fatalf("零数量提交不该动库存，实际 %d", got)
	}
	if got := orderReceiptCount(t, f, order.ID); got != 0 {
		t.Fatalf("零数量提交不该产生入库单，实际 %d", got)
	}

	rec = postForm(engine, "/admin/inventory/purchases/receipt", url.Values{
		"csrf_token": {"test-csrf"}, "projectId": {f.projectID}, "orderId": {order.ID},
		"requestId": {"PAGE-ZERO-2"},
		"unitPrice": {""},
		"lineId":    {order.Lines[0].ID},
		"quantity":  {"3"},
	})
	assertInventoryJump(t, rec, "ok")
	if got := f.stockQty(t, v.ID, wh.ID); got != 3 {
		t.Fatalf("有量的行应正常入库，实际 %d", got)
	}
}

func TestPurchaseReceiptFormRejectsMisalignedColumns(t *testing.T) {
	engine, f := newPurchasePageEngine(t)
	if engine == nil {
		return
	}
	wh, ext, _, p, v := seedPurchasePage(t, f)
	order := mustPurchaseOrder(t, f, "PO-MISSING", ext.ID, wh.ID, []purchasedto.PurchaseLineReq{purchaseLine(p, v, 5, 2)})
	for _, bad := range []string{"quantity", "lineId", "unitPrice"} {
		form := url.Values{"projectId": {f.projectID}, "orderId": {order.ID}, "requestId": {"missing-" + bad}, "lineId": {order.Lines[0].ID}, "quantity": {"2"}, "unitPrice": {"3"}}
		form.Add(bad, "")
		rec := postForm(engine, "/admin/inventory/purchases/receipt", form)
		if rec.Code != 400 || orderReceiptCount(t, f, order.ID) != 0 || f.stockQty(t, v.ID, wh.ID) != 0 {
			t.Fatalf("不等长列 %s 未整体拒绝 %d", bad, rec.Code)
		}
	}
}
