//go:build uitest

package feature

import (
	"context"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	cartdto "go_wp/internal/module/cart/dto"
	inventorydto "go_wp/internal/module/inventory/dto"
	orderdto "go_wp/internal/module/order/dto"
	paymentcontract "go_wp/internal/module/payment/contract"
	productdto "go_wp/internal/module/product/dto"
	json "go_wp/pkg/jsonx"
)

type shopVisitor struct {
	client              *http.Client
	base, project, csrf string
}

// 独立浏览器会话和本机回环地址，保留正式的请求限流、Cookie 签名与 CSRF 校验。
func (f *storefront) visitor(t *testing.T, n int) *shopVisitor {
	t.Helper()
	jar, err := cookiejar.New(nil)
	shopCheck(t, err)
	dialer := net.Dialer{LocalAddr: &net.TCPAddr{IP: net.IPv4(127, 0, 1, byte(n+1))}}
	client := &http.Client{Jar: jar, Timeout: 20 * time.Second, Transport: &http.Transport{DialContext: dialer.DialContext}}
	t.Cleanup(client.CloseIdleConnections)
	v := &shopVisitor{client: client, base: f.url, project: f.projectID}
	r, err := client.Get(f.url + "/api/site/user/session")
	shopCheck(t, err)
	defer r.Body.Close()
	v.csrf = r.Header.Get("X-CSRF-Token")
	if r.StatusCode != 200 || v.csrf == "" {
		t.Fatalf("会话失败 %d", r.StatusCode)
	}
	return v
}

type cartReply struct {
	Message string               `json:"message"`
	Data    cartdto.CheckoutResp `json:"data"`
	Status  int                  `json:"-"`
}

func (v *shopVisitor) post(ctx context.Context, op string, form url.Values) (cartReply, error) {
	var out cartReply
	form.Set("projectId", v.project)
	req, err := http.NewRequestWithContext(ctx, "POST", v.base+"/api/site/cart/"+op, strings.NewReader(form.Encode()))
	if err != nil {
		return out, err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("X-CSRF-Token", v.csrf)
	req.Header.Set("Accept-Language", "zh-CN")
	r, err := v.client.Do(req)
	if err != nil {
		return out, err
	}
	defer r.Body.Close()
	if token := r.Header.Get("X-CSRF-Token"); token != "" {
		v.csrf = token
	}
	body, err := io.ReadAll(r.Body)
	if err != nil {
		return out, err
	}
	out.Status = r.StatusCode
	if err := json.Unmarshal(body, &out); err != nil {
		return out, fmt.Errorf("%s %d: %.120s", op, r.StatusCode, body)
	}
	return out, nil
}

func (v *shopVisitor) add(t *testing.T, id string) {
	t.Helper()
	r, err := v.post(t.Context(), "add", url.Values{"variantId": {id}, "quantity": {"1"}})
	shopCheck(t, err)
	if r.Status != 200 {
		t.Fatalf("加购失败 %d %s", r.Status, r.Message)
	}
}

func (v *shopVisitor) checkout(ctx context.Context, key string) (cartReply, error) {
	return v.post(ctx, "checkout", url.Values{"requestId": {key}, "email": {key + "@example.invalid"}, "name": {"测试访客"}, "phone": {"13800000000"}, "country": {"CN"}, "address": {"测试地址"}, "paymentMethod": {"shop_test"}})
}

// 按访客回执逐一匹配订单、明细、支付交易、状态日志，并独立核算仓库实物与预占。
func (f *storefront) reconcile(t *testing.T, receipts map[string]int64, stock int) {
	t.Helper()
	var rows []struct {
		OrderNo, Status, VariantID, Trade string
		Total, Amount, Qty, Logs          int64
		Settled                           bool
	}
	shopCheck(t, f.db.Raw(`SELECT o.order_no,o.status,o.total,i.variant_id,i.quantity AS qty,p.amount_minor AS amount,p.provider_trade_no AS trade,
 (p.status='succeeded' AND o.transaction_id=p.provider_trade_no AND o.currency=p.currency AND o.paid_at IS NOT NULL AND p.paid_at IS NOT NULL) AS settled,
 (SELECT count(*) FROM order_status_logs WHERE order_id=o.id AND to_status='paid') AS logs
 FROM orders o LEFT JOIN order_items i ON i.order_id=o.id LEFT JOIN payment_transactions p ON p.project_id=o.project_id AND p.order_id=o.id AND p.kind='charge' WHERE o.project_id=?`, f.projectID).Scan(&rows).Error)
	if len(rows) != len(receipts) {
		t.Fatalf("订单/明细/支付 %d，成功回执 %d", len(rows), len(receipts))
	}
	seen := map[string]bool{}
	for _, r := range rows {
		if seen[r.OrderNo] || receipts[r.OrderNo] != r.Total || r.Total != 1234 || r.Total != r.Amount || !r.Settled || r.Status != "paid" || r.Logs != 1 || r.Qty != 1 || r.VariantID != f.first.blue || r.Trade != "local-"+r.OrderNo {
			t.Fatalf("交易与回执不符：%+v", r)
		}
		seen[r.OrderNo] = true
	}
	st, err := f.inventory.GetStock(t.Context(), &inventorydto.GetStockReq{ProjectID: f.projectID, VariantID: f.first.blue, WarehouseID: f.warehouse})
	shopCheck(t, err)
	if st.Quantity != stock || st.ReservedQuantity != len(rows) {
		t.Fatalf("实物/预占=%d/%d，预期 %d/%d", st.Quantity, st.ReservedQuantity, stock, len(rows))
	}
	facts, err := f.products.PublicVariants(t.Context(), &productdto.PublicVariantsReq{ProjectID: f.projectID, VariantIDs: f.first.blue})
	shopCheck(t, err)
	if len(facts) != 1 || facts[0].Available == nil || *facts[0].Available != stock-len(rows) {
		t.Fatalf("前台可售量与仓库不符：%+v", facts)
	}
}

// TestStorefrontPaidReceipt 校验即时入账、错额拒绝和同单重试。
func TestStorefrontPaidReceipt(t *testing.T) {
	f := newStorefront(t)
	v := f.visitor(t, 0)
	v.add(t, f.first.blue)
	r, err := v.checkout(t.Context(), "first-order")
	shopCheck(t, err)
	if r.Data.OrderNo == "" {
		t.Fatalf("建单失败 %d %s", r.Status, r.Message)
	}
	if !r.Data.Paid || r.Data.Status != "paid" {
		t.Errorf("访客收据未确认支付：%s paid=%t error=%s", r.Data.Status, r.Data.Paid, r.Data.PaymentError)
	}
	in := &paymentcontract.InitiateReq{ProjectID: f.projectID, ChannelCode: "shop_test", OrderNo: r.Data.OrderNo, Currency: r.Data.Currency, AmountMinor: r.Data.Total}
	shopCheck(t, f.payment.report(t.Context(), in))
	in.AmountMinor++
	if err := f.payment.report(t.Context(), in); err == nil {
		t.Fatal("错误金额回调不应生效")
	}
	v.add(t, f.first.blue)
	replay, err := v.checkout(t.Context(), "first-order")
	shopCheck(t, err)
	if !replay.Data.Paid || replay.Data.OrderNo != r.Data.OrderNo {
		t.Errorf("重试未返回已付款原单：%d %s %s", replay.Status, replay.Data.Status, replay.Message)
	}
	f.reconcile(t, map[string]int64{r.Data.OrderNo: 1234}, 10)
}

// TestStorefrontConcurrentCheckout 逐档放行独立访客并核对各档完整账实。
func TestStorefrontConcurrentCheckout(t *testing.T) {
	for _, n := range []int{10, 50, 100} {
		t.Run(fmt.Sprint(n), func(t *testing.T) {
			f := newStorefront(t)
			_, err := f.inventory.ChangeStock(t.Context(), &inventorydto.ChangeStockReq{ProjectID: f.projectID, Direction: "in", ReasonCode: "purchase_in", SourceType: "manual", Lines: []inventorydto.StockChangeLineReq{{VariantID: f.first.blue, WarehouseID: f.warehouse, Quantity: 10}}})
			shopCheck(t, err)
			type result struct {
				reply cartReply
				err   error
				cost  time.Duration
			}
			jobs := make([]result, n)
			start := make(chan struct{})
			var wg sync.WaitGroup
			visitors := make([]*shopVisitor, n)
			for i := range n {
				visitors[i] = f.visitor(t, i)
				visitors[i].add(t, f.first.blue)
			}
			for i, v := range visitors {
				wg.Go(func() {
					<-start
					at := time.Now()
					r, err := v.checkout(t.Context(), fmt.Sprintf("customer-%d", i))
					jobs[i] = result{r, err, time.Since(at)}
				})
			}
			at := time.Now()
			close(start)
			wg.Wait()
			elapsed := time.Since(at)
			times := make([]time.Duration, 0, n)
			paid := map[string]int64{}
			soldOut := 0
			failures := map[string]int{}
			for _, j := range jobs {
				times = append(times, j.cost)
				r := j.reply
				switch {
				case j.err != nil:
					failures[j.err.Error()]++
				case r.Status == 200 && r.Data.Paid && r.Data.OrderNo != "" && r.Data.Status == "paid":
					paid[r.Data.OrderNo] = r.Data.Total
				case r.Status == 400 && r.Message == "库存不足，无法下单":
					soldOut++
				default:
					failures[fmt.Sprintf("%d %s %s %s", r.Status, r.Message, r.Data.PaymentError, r.Data.Status)]++
				}
			}
			slices.Sort(times)
			t.Logf("商城并发=%d 成功=%d 售罄=%d 异常=%v 请求/秒=%.1f P95=%v P99=%v", n, len(paid), soldOut, failures, float64(n)/elapsed.Seconds(), times[(n*95+99)/100-1], times[(n*99+99)/100-1])
			if len(paid) != min(n, 20) || soldOut != n-len(paid) || len(failures) != 0 {
				t.Error("抢购结果不符")
			}
			f.reconcile(t, paid, 20)
			if n == 100 && len(paid) == 20 {
				numbers := make([]string, 0, len(paid))
				for no := range paid {
					numbers = append(numbers, no)
				}
				f.browser(t, numbers)
			}
		})
	}
}

// TestStorefrontWithdrawnProduct 下架前已签名的购物车不能成为继续购买的凭证。
func TestStorefrontWithdrawnProduct(t *testing.T) {
	f := newStorefront(t)
	v := f.visitor(t, 0)
	v.add(t, f.first.blue)
	ctx := t.Context()
	shopCheck(t, f.products.UpdateStatus(ctx, &productdto.ProductStatusReq{ProjectID: f.projectID, ID: f.first.id, Status: "draft"}))
	rows, err := f.products.PublicCatalog(ctx, &productdto.PublicCatalogReq{ProjectID: f.projectID, Lang: "zh-CN"})
	shopCheck(t, err)
	if rows.Total != 1 || len(rows.Items) != 1 || rows.Items[0].ID != f.second.id {
		t.Fatal("下架后目录仍包含商品")
	}
	fresh := f.visitor(t, 1)
	r, err := fresh.post(ctx, "add", url.Values{"variantId": {f.first.blue}, "quantity": {"1"}})
	shopCheck(t, err)
	if r.Status != http.StatusNotFound || r.Message != "商品规格不存在或已下架" {
		t.Errorf("下架商品拒绝响应不符：%d %s", r.Status, r.Message)
	}
	r, err = v.checkout(ctx, "after-withdraw")
	shopCheck(t, err)
	if r.Status != 400 || r.Data.OrderNo != "" {
		t.Errorf("旧购物车下架后仍可成交：%d %s", r.Status, r.Data.Status)
	}
	var count int64
	shopCheck(t, f.db.Table("orders").Where("project_id=?", f.projectID).Count(&count).Error)
	if count != 0 {
		t.Fatalf("下架后创建了 %d 张订单", count)
	}
	shopCheck(t, f.products.UpdateStatus(ctx, &productdto.ProductStatusReq{ProjectID: f.projectID, ID: f.first.id, Status: "published"}))
	price := 18.52
	_, err = f.products.UpdateVariant(ctx, &productdto.UpdateVariantReq{ProjectID: f.projectID, ID: f.first.blue, Price: &price})
	shopCheck(t, err)
	r, err = v.checkout(ctx, "after-restore")
	shopCheck(t, err)
	if !r.Data.Paid || r.Data.Total != 1852 {
		t.Fatalf("重新上架后旧购物车应使用新价格：%d %s", r.Data.Total, r.Message)
	}
}

// TestStorefrontConcurrentReplay 同一结算键重复送达，只准有一份订单、支付与预占。
func TestStorefrontConcurrentReplay(t *testing.T) {
	f := newStorefront(t)
	const n = 8
	var replies [n]cartReply
	var errs [n]error
	start := make(chan struct{})
	var wg sync.WaitGroup
	for i := range n {
		v := f.visitor(t, i)
		v.add(t, f.first.blue)
		wg.Go(func() { <-start; replies[i], errs[i] = v.checkout(t.Context(), "same-checkout") })
	}
	close(start)
	wg.Wait()
	paid := map[string]int64{}
	for i, r := range replies {
		shopCheck(t, errs[i])
		if r.Status != 200 || r.Data.OrderNo == "" || r.Data.OrderNo != replies[0].Data.OrderNo {
			t.Fatalf("重复提交未命中原单：%d %s %s", r.Status, r.Message, r.Data.OrderNo)
		}
		if r.Data.Paid {
			paid[r.Data.OrderNo] = r.Data.Total
		}
	}
	if len(paid) != 1 {
		t.Fatalf("实际成功单数 %d", len(paid))
	}
	f.reconcile(t, paid, 10)
}

// TestStorefrontDelayedPayment 延迟回调和取消交错，记录迟付，不复活已取消的订单。
func TestStorefrontDelayedPayment(t *testing.T) {
	f := newStorefront(t)
	f.payment.delay.Store(true)
	ctx := t.Context()
	v := f.visitor(t, 0)
	v.add(t, f.first.blue)
	r, err := v.checkout(ctx, "late-payment")
	shopCheck(t, err)
	if r.Status != 200 || r.Data.Paid || r.Data.Status != "pending" || r.Data.PaymentError != "" || f.reservedOf(t, f.first.blue) != 1 {
		t.Fatalf("待付事实错误：%+v", r)
	}
	in := &paymentcontract.InitiateReq{ProjectID: f.projectID, ChannelCode: "shop_test", OrderNo: r.Data.OrderNo, Currency: r.Data.Currency, AmountMinor: 1234}
	bad := &shopPayment{engine: f.payment.engine, secret: "wrong-test-signature"}
	if err := bad.report(ctx, in); err == nil {
		t.Fatal("错误签名被接受")
	}
	in.AmountMinor++
	if err := f.payment.report(ctx, in); err == nil {
		t.Fatal("待付单接受了错误金额")
	}
	in.AmountMinor--
	var pending int64
	shopCheck(t, f.db.Raw(`SELECT count(*) FROM orders o JOIN payment_transactions p ON p.order_id=o.id AND p.project_id=o.project_id WHERE o.project_id=? AND o.id=? AND o.status='pending' AND o.paid_at IS NULL AND p.status='pending'`, f.projectID, r.Data.OrderID).Scan(&pending).Error)
	if pending != 1 {
		t.Fatal("验签或金额失败污染了支付状态")
	}
	_, err = f.orders.CancelOrder(ctx, &orderdto.CancelOrderReq{ProjectID: f.projectID, OrderID: r.Data.OrderID, Reason: "访客取消"})
	shopCheck(t, err)
	for range 2 {
		shopCheck(t, f.payment.report(ctx, in))
	}
	var n int64
	shopCheck(t, f.db.Raw(`SELECT count(*) FROM orders o JOIN payment_transactions p ON o.id=p.order_id AND o.project_id=p.project_id WHERE o.project_id=? AND o.id=? AND o.status='cancelled' AND o.paid_at IS NULL AND p.status='succeeded' AND p.error_code='manual_review'`, f.projectID, r.Data.OrderID).Scan(&n).Error)
	if n != 1 || f.reservedOf(t, f.first.blue) != 0 || f.stockOf(t, f.first.blue) != 10 {
		t.Fatal("迟付未转人工核对或重新占用库存")
	}
}

// TestStorefrontBundleLastUnit 组合消耗 2 件主品和 1 件配品，再单买 1 件配品。最后一套只能成交一次。
func TestStorefrontBundleLastUnit(t *testing.T) {
	f := newStorefront(t)
	ctx := t.Context()
	_, err := f.inventory.ChangeStock(ctx, &inventorydto.ChangeStockReq{ProjectID: f.projectID, Direction: "out", ReasonCode: "damage_out", SourceType: "manual", Lines: []inventorydto.StockChangeLineReq{{VariantID: f.first.blue, WarehouseID: f.warehouse, Quantity: 8}}})
	shopCheck(t, err)
	_, err = f.products.UpdateVariant(ctx, &productdto.UpdateVariantReq{ProjectID: f.projectID, ID: f.first.blue, SKULines: []productdto.SKULineReq{{SKUCode: "SKU-棉质口袋短袖", Qty: 2}, {SKUCode: "SKU-宽松圆领短袖", Qty: 1}}})
	shopCheck(t, err)
	var replies [2]cartReply
	var errs [2]error
	var wg sync.WaitGroup
	start := make(chan struct{})
	for i := range 2 {
		v := f.visitor(t, i)
		v.add(t, f.first.blue)
		v.add(t, f.second.blue)
		wg.Go(func() { <-start; replies[i], errs[i] = v.checkout(ctx, fmt.Sprintf("last-%d", i)) })
	}
	close(start)
	wg.Wait()
	var winner uint64
	soldOut := 0
	for i, r := range replies {
		shopCheck(t, errs[i])
		if r.Status == 200 && r.Data.Paid && r.Data.Total == 2468 {
			winner = r.Data.OrderID
		} else if r.Status == 400 && r.Message == "库存不足，无法下单" {
			soldOut++
		} else {
			t.Fatalf("组合结算异常：%+v", r)
		}
	}
	if winner == 0 || soldOut != 1 {
		t.Fatal("最后一套重复售出或未成交")
	}
	check := func(first, second, reserved int) {
		t.Helper()
		for code, n := range map[string]int{"SKU-棉质口袋短袖": first, "SKU-宽松圆领短袖": second} {
			sku, err := f.inventory.GetSKU(ctx, f.projectID, code)
			shopCheck(t, err)
			if sku.OnHand != n || sku.Reserved != reserved || sku.Available != n-reserved {
				t.Fatalf("组合库存不符：%+v", sku)
			}
		}
	}
	check(2, 10, 2)
	var ids []uint64
	shopCheck(t, f.db.Table("order_items").Where("order_id=?", winner).Pluck("id", &ids).Error)
	if len(ids) != 2 {
		t.Fatalf("成交明细 %v", ids)
	}
	shipment, err := f.orders.ShipOrder(ctx, &orderdto.ShipOrderReq{OrderID: winner, ProjectID: f.projectID, CarrierName: "本地配送", TrackingNo: "LOCAL001", Lines: []orderdto.ShipLineReq{{OrderItemID: ids[0], Quantity: 1}, {OrderItemID: ids[1], Quantity: 1}}})
	shopCheck(t, err)
	check(0, 8, 0)
	var total int
	shopCheck(t, f.db.Raw(`SELECT COALESCE(sum(delta),0) FROM inventory_stock_movements WHERE project_id=? AND warehouse_id=? AND source_type='order_shipment' AND source_ref=?`, f.projectID, f.warehouse, shipment.ShipmentNo).Scan(&total).Error)
	if total != -4 {
		t.Fatalf("出库流水合计 %d，预期 -4", total)
	}
}
