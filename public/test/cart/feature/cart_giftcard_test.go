package feature

import (
	projectcontract "go_wp/internal/module/project/contract"
	"testing"
	"time"

	"github.com/google/uuid"
	cartdto "go_wp/internal/module/cart/dto"
	cartservice "go_wp/internal/module/cart/service"
	giftcarddto "go_wp/internal/module/giftcard/dto"
	giftcardservice "go_wp/internal/module/giftcard/service"
	ordercontract "go_wp/internal/module/order/contract"
	orderdto "go_wp/internal/module/order/dto"
	projectservice "go_wp/internal/module/project/service"
	usercontract "go_wp/internal/module/user/contract"
	"go_wp/public/test/support"
	"gorm.io/gorm"
)

// 隔离库使用故障网关，确保支付和原卡退款不依赖外部渠道。
func TestGiftCardCheckoutLifecyclePG(t *testing.T) {
	f := cartFixtureOnDB(t, support.NewMigratedPGTestDB(t), failingGateway{})
	f.setShippingPolicy(t, 0, 0)
	p, v := f.addProduct(t, "储值实付", 10, 25)
	site := f.publishCartProducts(t, "cards.example.test", p)
	ctx := cartservice.WithSiteScope(t.Context(), site, "cards.example.test")
	s := giftcardservice.NewService(f.db, f.projects, projectservice.NewSiteService(f.db, nil), f.users)
	check := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	guest, err := f.users.EnsureGuestAccount(ctx, &usercontract.GuestAccountInput{Email: "buyer@example.com", Name: "张三"})
	check(err)
	uid := guest.UserID
	add := func(user *uint64) *cartdto.CartCheckoutReq {
		t.Helper()
		snap, e := f.cart.Add(ctx, &cartdto.CartAddReq{ProjectID: f.projectID, VariantID: v, Quantity: 1, UserID: user})
		check(e)
		req := f.checkoutReq(snap.Cookie)
		req.UserID = user
		req.RequestID = uuid.NewString()
		return req
	}
	req := add(&uid)
	quote, err := f.cart.CheckoutQuote(ctx, req)
	check(err)
	if quote.Total != 1000 {
		t.Fatalf("应付金额 %d", quote.Total)
	}
	issue := giftcarddto.IssueReq{RequestID: uuid.NewString(), ProjectID: f.projectID, SiteID: site, UserID: uid, Name: "节日礼金", Amount: "9.99", Currency: quote.Currency, Days: 365, Reason: "回馈"}
	check(s.Issue(ctx, &issue, 1))
	check(s.Issue(ctx, &issue, 1))
	issue.Amount = "12.00"
	if s.Issue(ctx, &issue, 1) == nil {
		t.Fatal("幂等键复用于其他请求")
	}
	req.PaymentMethod = "gc:" + issue.RequestID
	if _, e := f.cart.CheckoutQuote(ctx, req); e == nil {
		t.Fatal("余额差一分仍通过")
	}
	change := func(action, amount string, days int) {
		t.Helper()
		in := giftcarddto.ChangeReq{RequestID: uuid.NewString(), ProjectID: f.projectID, SiteID: site, CardID: issue.RequestID, Action: action, Amount: amount, Days: days, Reason: "核对"}
		check(s.Change(ctx, &in, 1))
		check(s.Change(ctx, &in, 1))
	}
	change("top_up", "2.01", 0)
	for _, wrong := range []string{uuid.NewString(), "bad"} {
		bad := *req
		bad.PaymentMethod = "gc:" + wrong
		if _, e := f.cart.CheckoutQuote(ctx, &bad); e == nil {
			t.Fatal("无效卡号通过")
		}
	}
	anon := add(nil)
	anon.PaymentMethod = req.PaymentMethod
	if _, e := f.cart.CheckoutQuote(ctx, anon); e == nil {
		t.Fatal("匿名核价通过")
	}
	for _, bad := range []struct {
		p, site, currency string
		uid               uint64
	}{{uuid.NewString(), site, quote.Currency, uid}, {f.projectID, uuid.NewString(), quote.Currency, uid}, {f.projectID, site, "XXX", uid}, {f.projectID, site, quote.Currency, uid + 1}} {
		rows, e := s.Choices(ctx, bad.p, bad.site, bad.uid, bad.currency, 1000)
		check(e)
		if len(rows) > 0 {
			t.Fatal("越权或错币仍能选卡")
		}
	}
	quote, err = f.cart.CheckoutQuote(ctx, req)
	check(err)
	req.QuoteToken = quote.QuoteToken
	forged := *req
	forged.RequestID = uuid.NewString()
	if _, e := f.cart.Checkout(ctx, &forged); e == nil {
		t.Fatal("可以更换请求号重放旧支付报价")
	}
	forged = *req
	forged.QuoteToken = ""
	if _, e := f.cart.Checkout(ctx, &forged); e == nil {
		t.Fatal("没有令牌仍可扣卡")
	}
	forged = *req
	forged.PaymentMethod = "bacs"
	if _, e := f.cart.Checkout(ctx, &forged); e == nil {
		t.Fatal("选卡报价被换成其他渠道")
	}
	change("freeze", "", 0)
	if _, e := f.cart.Checkout(ctx, req); e == nil {
		t.Fatal("冻结后旧报价仍能扣卡")
	}
	change("unfreeze", "", 0)
	res, e := f.cart.Checkout(ctx, req)
	check(e)
	again, e := f.cart.Checkout(ctx, req)
	check(e)
	if res.OrderID != again.OrderID {
		t.Fatal("重复扣卡")
	}
	balance := func(want int64) {
		t.Helper()
		page, err := s.Account(ctx, f.projectID, site, uid)
		check(err)
		var sum int64
		for _, row := range page.Entries {
			if row.OperatorID != 0 || row.Reason != "" {
				t.Fatal("访客可见运营备注")
			}
			sum += row.Delta
		}
		if len(page.Cards) != 1 || page.Cards[0].Balance != want || sum != want {
			t.Fatalf("余额或流水 %+v，期望 %d", page, want)
		}
	}
	balance(200)
	if _, e := f.orders.PayOrder(ctx, &orderdto.PayOrderReq{OrderID: res.OrderID, PaymentMethod: req.PaymentMethod}); e == nil {
		t.Fatal("手工支付可冒用卡支付方式")
	}
	for _, channel := range []string{req.PaymentMethod, "bacs"} {
		e = f.db.Transaction(func(tx *gorm.DB) error {
			_, err := f.orders.ApplyPaymentTx(ctx, tx, &ordercontract.PaymentSettlement{ProjectID: f.projectID, OrderID: res.OrderID, OrderNo: res.OrderNo, Currency: quote.Currency, AmountMinor: quote.Total, ProviderTradeNo: "test", ChannelCode: channel})
			return err
		})
		if e == nil {
			t.Fatal("外部渠道能够重复认领卡订单")
		}
	}
	check(f.orders.RefundNoReturn(ctx, &orderdto.RefundNoReturnReq{ProjectID: f.projectID, OrderID: res.OrderID, Amount: 3.05, Reason: "部分补偿"}))
	balance(505)
	change("freeze", "", 0)
	f.setSiteFeatures(t, site, 0)
	reconcileOldOrder(t, f, res.OrderID, projectcontract.FeatureGiftCard)
	if _, e := s.Account(ctx, f.projectID, site, uid); e == nil || s.Issue(ctx, &issue, 1) == nil {
		t.Fatal("停用后仍能查看或发行礼品卡")
	}
	_, err = f.orders.CancelOrder(ctx, &orderdto.CancelOrderReq{OrderID: res.OrderID, Reason: "退回余款"})
	check(err)
	f.enableCommerce(t, site)
	balance(1200)
	check(f.db.Table("gift_cards").Where("id=?", issue.RequestID).Update("expires_at", time.Now().Add(-time.Hour)).Error)
	stats := func(expired, frozen, available int64) {
		t.Helper()
		page, e := s.Admin(ctx, &giftcarddto.Query{ProjectID: f.projectID, SiteID: site})
		check(e)
		for _, row := range page.Summary {
			if row.Currency == quote.Currency && row.Count == 1 && row.Issued == 999 && row.TopUps == 201 && row.Balance == 1200 && row.Expired == expired && row.Frozen == frozen && row.Available == available {
				return
			}
		}
		t.Fatalf("资金总览异常 %+v", page.Summary)
	}
	stats(1200, 0, 0)
	change("extend", "", 7)
	stats(0, 1200, 0)
	change("unfreeze", "", 0)
	stats(0, 0, 1200)
	req2 := add(&uid)
	req2.PaymentMethod = req.PaymentMethod
	q, e := f.cart.CheckoutQuote(ctx, req2)
	check(e)
	req2.QuoteToken = q.QuoteToken
	paid, e := f.cart.Checkout(ctx, req2)
	check(e)
	balance(200)
	check(f.orders.RefundOrder(ctx, &orderdto.RefundOrderReq{OrderID: paid.OrderID, Original: true, Reason: "原卡全退"}))
	balance(1200)
	// 同时提交独立、有效的两份报价，余额只够其中一单。
	type result struct {
		res *cartdto.CheckoutResp
		err error
	}
	outcomes := make(chan result, 2)
	ready := make(chan struct{})
	for range 2 {
		concurrent := add(&uid)
		concurrent.PaymentMethod = req.PaymentMethod
		q, e := f.cart.CheckoutQuote(ctx, concurrent)
		check(e)
		concurrent.QuoteToken = q.QuoteToken
		go func() {
			<-ready
			paid, err := f.cart.Checkout(ctx, concurrent)
			outcomes <- result{paid, err}
		}()
	}
	close(ready)
	success := 0
	for range 2 {
		out := <-outcomes
		if out.err == nil {
			paid = out.res
			success++
		}
	}
	if success != 1 {
		t.Fatalf("并发支付成功笔数为 %d", success)
	}
	balance(200)
	check(f.orders.RefundOrder(ctx, &orderdto.RefundOrderReq{OrderID: paid.OrderID, Original: true, Reason: "并发支付后全退"}))
	balance(1200)
	second := issue
	second.RequestID = uuid.NewString()
	second.Currency = "EUR"
	if second.Currency == quote.Currency {
		second.Currency = "USD"
	}
	check(s.Issue(ctx, &second, 1))
	stats(0, 0, 1200)
	page, e := s.Admin(ctx, &giftcarddto.Query{ProjectID: f.projectID, SiteID: site})
	check(e)
	if len(page.Summary) != 2 {
		t.Fatalf("跨币种资金混合 %+v", page.Summary)
	}

	// 手动建单和 API 导入不能指定站内储值，异常状态也不能被改成已付款。
	manual := &orderdto.CreateOrderReq{ProjectID: f.projectID, PaymentMethod: req.PaymentMethod, CustomerEmail: req.Email, CustomerName: req.Name, CustomerPhone: req.Phone, Shipping: req.Shipping, Items: []orderdto.OrderItemReq{{VariantID: v, Quantity: 1}}}
	if _, err := f.orders.CreateAdminOrder(ctx, manual); err == nil {
		t.Fatal("手工建单接受伪造卡支付")
	}
	if _, err := f.orders.CreateAPIOrder(ctx, manual); err == nil {
		t.Fatal("API 建单接受伪造卡支付")
	}
	manual.PaymentMethod = "bacs"
	regular, err := f.orders.CreateAdminOrder(ctx, manual)
	check(err)
	if _, e := f.orders.PayOrder(ctx, &orderdto.PayOrderReq{OrderID: regular.ID, PaymentMethod: req.PaymentMethod}); e == nil {
		t.Fatal("手工记账绕过扣卡")
	}
	check(f.db.Table("orders").Where("id=?", regular.ID).Update("payment_method", req.PaymentMethod).Error)
	if e := f.orders.ChangeStatus(ctx, &orderdto.ChangeStatusReq{OrderID: regular.ID, ToStatus: "paid"}); e == nil {
		t.Fatal("异常待付卡订单被手工改成已付")
	}
	var row struct{ Status string }
	check(f.db.Table("orders").Where("id=?", regular.ID).Take(&row).Error)
	if row.Status != "pending" {
		t.Fatalf("订单状态被错误改动 %+v", row)
	}
}
