package feature

import (
	"strings"
	"testing"

	orderdto "go_wp/internal/module/order/dto"
	orderenums "go_wp/internal/module/order/enums"
	ordermodel "go_wp/internal/module/order/model"
	orderservice "go_wp/internal/module/order/service"
	productcontract "go_wp/internal/module/product/contract"
	productdto "go_wp/internal/module/product/dto"
	json "go_wp/pkg/jsonx"
)

func TestCouponEligibilitySnapshotRefundAndReadContextPG(t *testing.T) {
	f := newOrderFixture(t)
	ctx := t.Context()
	pa, a := f.addProduct(t, "定向券商品", 30, 100)
	pb, b := f.addProduct(t, "排除券商品", 20, 100)
	c := f.addCoupon(t, &orderdto.CouponSaveReq{Code: "target", DiscountType: "fixed", DiscountValue: 900, CouponEligibility: orderdto.CouponEligibility{ProductIDs: []string{pa, pb}, ExcludedVariantIDs: []string{b}, MinimumQuantity: 3, AllowedEmails: []string{"BUYER@example.com"}}})
	valid, err := f.orders.ValidateCoupon(ctx, &orderdto.CouponValidateReq{ProjectID: f.projectID, Code: c.Code, Subtotal: 100000})
	if err != nil || valid.Usable || valid.Message != orderenums.ErrCouponContext {
		t.Fatalf("缺商品上下文不得只看传入总额: %+v %v", valid, err)
	}
	for _, tc := range []struct {
		name, email string
		qty         int
		want        bool
	}{{"合格", "buyer@example.com", 3, true}, {"不足件数", "buyer@example.com", 2, false}, {"邮箱不符", "other@example.com", 3, false}} {
		t.Run(tc.name, func(t *testing.T) {
			req := f.createBaseReq(a, tc.qty)
			req.CustomerEmail = tc.email
			req.CouponCode = c.Code
			req.Items = append(req.Items, orderdto.OrderItemReq{VariantID: b, Quantity: 2})
			before := f.orderCount(t)
			res, err := f.orders.CreateOrder(ctx, req)
			if !tc.want {
				if err == nil || f.orderCount(t) != before {
					t.Fatalf("不合格应无建单副作用: %+v %v", res, err)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			detail, err := f.orders.GetOrder(ctx, &orderdto.GetOrderReq{ProjectID: f.projectID, OrderID: res.ID})
			if err != nil {
				t.Fatal(err)
			}
			var aid, bid uint64
			for _, it := range detail.Items {
				if strings.Contains(string(it.CouponSnapshot), "buyer@example.com") || strings.Contains(string(it.CouponSnapshot), "allowedEmails") {
					t.Fatal("冻结快照泄露邮箱规则")
				}
				if it.VariantID == a {
					aid = it.ID
					if it.CouponDiscount != 900 || it.LineDiscount != 900 || it.LineTotal != 8100 {
						t.Fatalf("合格行分摊错误: %+v", it)
					}
				} else {
					bid = it.ID
					if it.LineDiscount != 0 || it.LineTotal != 4000 {
						t.Fatalf("排除行不得受益: %+v", it)
					}
				}
			}
			if _, err := f.orders.PayOrder(ctx, &orderdto.PayOrderReq{OrderID: res.ID, PaymentMethod: "offline", TransactionID: "target-payment"}); err != nil {
				t.Fatal(err)
			}
			detail, err = f.orders.GetOrder(ctx, &orderdto.GetOrderReq{ProjectID: f.projectID, OrderID: res.ID})
			if err != nil || detail.Head.UserID == nil {
				t.Fatalf("读支付订单 %v", err)
			}
			ra := f.requestReturn(t, res.ID, *detail.Head.UserID, aid, 1)
			rb := f.requestReturn(t, res.ID, *detail.Head.UserID, bid, 1)
			if ra.RefundAmount != 2700 || rb.RefundAmount != 2000 {
				t.Fatalf("退款不能把A专属券均摊给B: A=%d B=%d", ra.RefundAmount, rb.RefundAmount)
			}
		})
	}
}

func TestAutomaticCouponSelectionManualPriorityAndRegisteredIdentityPG(t *testing.T) {
	f := newOrderFixture(t)
	ctx := t.Context()
	pa, a := f.addProduct(t, "自动券商品", 30, 100)
	eligibility := orderdto.CouponEligibility{ProductIDs: []string{pa}}
	first := f.addCoupon(t, &orderdto.CouponSaveReq{Code: "auto-one", Name: "自动优惠", AutoApply: true, DiscountType: "fixed", DiscountValue: 101, CouponEligibility: eligibility})
	f.addCoupon(t, &orderdto.CouponSaveReq{Code: "auto-two", AutoApply: true, DiscountType: "fixed", DiscountValue: 101, CouponEligibility: eligibility})
	f.addCoupon(t, &orderdto.CouponSaveReq{Code: "registered", AutoApply: true, DiscountType: "fixed", DiscountValue: 501, CouponEligibility: orderdto.CouponEligibility{RegisteredOnly: true}})
	f.addCoupon(t, &orderdto.CouponSaveReq{Code: "manual", DiscountType: "fixed", DiscountValue: 1, CouponEligibility: eligibility})
	for _, tc := range []struct {
		code string
		want int64
	}{{"", 101}, {"manual", 1}, {"", 101}} {
		req := f.createBaseReq(a, 1)
		req.CouponCode = tc.code
		made, err := f.orders.CreateOrder(ctx, req)
		if err != nil {
			t.Fatal(err)
		}
		d, err := f.orders.GetOrder(ctx, &orderdto.GetOrderReq{ProjectID: f.projectID, OrderID: made.ID})
		if err != nil {
			t.Fatal(err)
		}
		if made.Total != 3000-tc.want {
			t.Fatalf("未登录邮箱不能成为注册资格，自动择优/显式优先: %+v", made)
		}
		if tc.code == "" {
			var fact struct {
				CouponID uint64 `json:"couponId"`
			}
			if err := json.Unmarshal(d.Items[0].CouponSnapshot, &fact); err != nil {
				t.Fatal(err)
			}
			if fact.CouponID != first.ID || strings.Contains(string(d.Items[0].CouponSnapshot), "AUTO-ONE") {
				t.Fatalf("自动券同额稳定ID且不公开码: %+v", d)
			}
		}
	}
}

func TestAdjustOrderItemsPreservesFrozenDiscountComponentsPG(t *testing.T) {
	f := newOrderFixture(t)
	ctx := t.Context()
	pa, a := f.addProduct(t, "改单优惠原行", 30, 100)
	_, b := f.addProduct(t, "改单删除原行", 20, 100)
	_, added := f.addProduct(t, "改单新增行", 75, 100)
	f.addCoupon(t, &orderdto.CouponSaveReq{Code: "frozen", DiscountType: "fixed", DiscountValue: 900, CouponEligibility: orderdto.CouponEligibility{ProductIDs: []string{pa}}})
	f.orders = orderservice.NewService(orderservice.ServiceDeps{DB: f.db, Product: f.products, Inventory: f.inventory, Guest: f.users, Projects: f.projects, Membership: &stubOrderMembership{percent: 10}})
	if err := f.orders.SaveDiscountRule(ctx, &orderdto.DiscountRuleResp{ProjectID: f.projectID, Name: "原行活动", Status: 1, Priority: 1, Conditions: []orderdto.DiscountRuleConditionReq{{Kind: "products", Values: []string{pa}}}, Actions: []orderdto.DiscountRuleActionReq{{Kind: "fixed", Value: 100}}}); err != nil {
		t.Fatal(err)
	}
	req := f.createBaseReq(a, 3)
	req.CouponCode = "frozen"
	req.Items = append(req.Items, orderdto.OrderItemReq{VariantID: b, Quantity: 2})
	made, err := f.orders.CreateOrder(ctx, req)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.orders.PayOrder(ctx, &orderdto.PayOrderReq{OrderID: made.ID, PaymentMethod: "offline", TransactionID: "frozen-payment"}); err != nil {
		t.Fatal(err)
	}
	d, err := f.orders.GetOrder(ctx, &orderdto.GetOrderReq{ProjectID: f.projectID, OrderID: made.ID})
	if err != nil {
		t.Fatal(err)
	}
	var original *orderdto.OrderItemResp
	for _, it := range d.Items {
		if it.VariantID == a {
			original = it
		}
	}
	if original == nil || original.RuleDiscount != 100 || original.CouponDiscount != 900 || original.MembershipDiscount <= 0 {
		t.Fatalf("初始分项未冻结: %+v", d.Items)
	}
	adjust := &orderdto.AdjustOrderItemsReq{ProjectID: f.projectID, OrderID: made.ID, OperatorID: 9, Reason: "客户减量换购", Items: []orderdto.AdjustOrderItemLine{{OrderItemID: original.ID, Quantity: 1}, {VariantID: added, Quantity: 2}}}
	if err := f.orders.AdjustOrderItems(ctx, adjust); err != nil {
		t.Fatal(err)
	}
	d, err = f.orders.GetOrder(ctx, &orderdto.GetOrderReq{ProjectID: f.projectID, OrderID: made.ID})
	if err != nil {
		t.Fatal(err)
	}
	wantMember := original.MembershipDiscount / 3
	wantDiscount := int64(300) + wantMember + 33
	if d.Head.Subtotal != 18000 || d.Head.DiscountTotal != 300 || d.Head.MembershipDiscountTotal != wantMember || d.Head.DiscountAmount != wantDiscount || d.Head.Total != 18000-wantDiscount {
		t.Fatalf("改单头不平衡或丢失分项: %+v", d.Head)
	}
	var freshID uint64
	for _, it := range d.Items {
		if it.VariantID == added {
			freshID = it.ID
			if it.LineDiscount != 0 {
				t.Fatal("新增行不应继承冻结优惠")
			}
		}
	}
	// 有优惠的原行禁止增量或改价，且拒绝后库存和金额不变。
	adjust.Items = []orderdto.AdjustOrderItemLine{{OrderItemID: original.ID, Quantity: 2}, {OrderItemID: freshID, Quantity: 2}}
	if err := f.orders.AdjustOrderItems(ctx, adjust); err == nil || !strings.Contains(err.Error(), orderenums.ErrDiscountFrozen) {
		t.Fatalf("冻结优惠行增量应冲突: %v", err)
	}
	adjust.Items = []orderdto.AdjustOrderItemLine{{OrderItemID: freshID, Quantity: 2}}
	if err := f.orders.AdjustOrderItems(ctx, adjust); err != nil {
		t.Fatal(err)
	}
	d, err = f.orders.GetOrder(ctx, &orderdto.GetOrderReq{ProjectID: f.projectID, OrderID: made.ID})
	if err != nil {
		t.Fatal(err)
	}
	if len(d.Items) != 1 || d.Head.DiscountAmount != 0 || d.Head.MembershipDiscountTotal != 0 || d.Head.DiscountTotal != 0 || d.Head.Total != 15000 {
		t.Fatalf("删完受益行不能把优惠挪给新行: %+v", d)
	}
	var rows []ordermodel.OrderItemEntity
	if err := f.db.Where("order_id = ?", made.ID).Find(&rows).Error; err != nil || len(rows) != 1 || rows[0].LineDiscount != 0 {
		t.Fatalf("冻结明细落库不一致: %+v %v", rows, err)
	}
}

func TestCategoryRuleUsesFrozenIdentityAndPreservesDisplayNamesPG(t *testing.T) {
	f := newOrderFixture(t)
	ctx := t.Context()
	product, variant := f.addProduct(t, "分类促销保留快照", 10, 10)
	cat, err := f.products.CreateCategory(ctx, &productdto.CreateCategoryReq{ProjectID: f.projectID, Name: "历史分类名称", Slug: "frozen-category"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.products.Update(ctx, &productdto.UpdateReq{ProjectID: f.projectID, ID: product, CategoryIDs: []string{cat.ID}}); err != nil {
		t.Fatal(err)
	}
	if err := f.orders.SaveDiscountRule(ctx, &orderdto.DiscountRuleResp{ProjectID: f.projectID, Name: "分类减免", Status: 1, Priority: 1, Conditions: []orderdto.DiscountRuleConditionReq{{Kind: "categories", Values: []string{cat.ID}}}, Actions: []orderdto.DiscountRuleActionReq{{Kind: "fixed", Value: 101}}}); err != nil {
		t.Fatal(err)
	}
	made, err := f.orders.CreateOrder(ctx, f.createBaseReq(variant, 1))
	if err != nil {
		t.Fatal(err)
	}
	d, err := f.orders.GetOrder(ctx, &orderdto.GetOrderReq{ProjectID: f.projectID, OrderID: made.ID})
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	var fact productcontract.PurchaseSnapshot
	if len(d.Items) != 1 || json.Unmarshal(d.Items[0].CategorySnapshot, &names) != nil || len(names) != 1 || names[0] != "历史分类名称" || json.Unmarshal(d.Items[0].PurchaseSnapshot, &fact) != nil || len(fact.CategoryIDs) != 1 || fact.CategoryIDs[0] != cat.ID || d.Items[0].RuleDiscount != 101 || made.Total != 899 {
		t.Fatalf("分类身份用于规则、名称用于历史显示必须同时保留: %+v %+v", d, fact)
	}
}
