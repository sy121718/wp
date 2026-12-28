package feature

import (
	"fmt"
	"github.com/google/uuid"
	orderdto "go_wp/internal/module/order/dto"
	ordermodel "go_wp/internal/module/order/model"
	orderservice "go_wp/internal/module/order/service"
	projectcontract "go_wp/internal/module/project/contract"
	projectdto "go_wp/internal/module/project/dto"
	projectservice "go_wp/internal/module/project/service"
	"go_wp/public/test/support"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestTaxRulesExclusiveInclusiveDiscountShippingAndFrozenRefundPG(t *testing.T) {
	for _, included := range []bool{false, true} {
		t.Run(fmt.Sprint(included), func(t *testing.T) {
			f := newOrderFixture(t)
			ctx := t.Context()
			_, variant := f.addProduct(t, "精确税额商品", 10.01, 30)
			f.addCoupon(t, &orderdto.CouponSaveReq{Code: "tax-discount", DiscountType: "fixed", DiscountValue: 101})
			save := &orderdto.TaxRuleSaveReq{TaxScopeReq: orderdto.TaxScopeReq{ProjectID: f.projectID}, Name: "测试税", Country: "CN", Province: "广东", Rate: "10", PricesIncludeTax: included, TaxShipping: true, Enabled: true}
			if err := f.orders.SaveTaxRule(ctx, save); err != nil {
				t.Fatal(err)
			}
			req := f.createBaseReq(variant, 3)
			req.Shipping.Country = "CN"
			req.Shipping.Province = "广东"
			req.ShippingTotal = 1001
			req.CouponCode = "tax-discount"
			made, err := f.orders.CreateOrder(ctx, req)
			if err != nil {
				t.Fatal(err)
			}
			d, err := f.orders.GetOrder(ctx, &orderdto.GetOrderReq{ProjectID: f.projectID, OrderID: made.ID})
			if err != nil {
				t.Fatal(err)
			}
			wantTotal, wantTax, wantLine, wantNet := int64(4293), int64(390), int64(3192), int64(2902)
			if included {
				wantTotal, wantTax, wantLine, wantNet = 3903, 355, 2902, 2638
			}
			if made.Total != wantTotal || d.Head.TaxTotal != wantTax || d.Head.NetSubtotal != wantNet || d.Items[0].LineTotal != wantLine || d.Head.PricesIncludeTax != included {
				t.Fatalf("含税%v计价不平: head=%+v line=%+v", included, d.Head, d.Items[0])
			}
			if _, err := f.orders.PayOrder(ctx, &orderdto.PayOrderReq{OrderID: made.ID, PaymentMethod: "offline"}); err != nil {
				t.Fatal(err)
			}
			// 改税率不能改变原行退款；三次一件退款守恒，运费及其税额保持原配送费用。
			list, err := f.orders.TaxRules(ctx, &orderdto.TaxScopeReq{ProjectID: f.projectID})
			if err != nil {
				t.Fatal(err)
			}
			save.ID = list.Rules[0].ID
			save.Rate = "20"
			if err := f.orders.SaveTaxRule(ctx, save); err != nil {
				t.Fatal(err)
			}
			for n := 0; n < 3; n++ {
				ret := f.requestReturn(t, made.ID, *d.Head.UserID, d.Items[0].ID, 1)
				if _, err := f.orders.ApproveReturn(ctx, &orderdto.ReturnReviewReq{ReturnID: ret.ID, AutoReceive: true}); err != nil {
					t.Fatal(err)
				}
			}
			var refunds []ordermodel.TaxRefundEntity
			if err := f.db.Where("project_id = ? AND order_id = ?", f.projectID, made.ID).Order("create_time").Find(&refunds).Error; err != nil {
				t.Fatal(err)
			}
			var amount, tax int64
			for _, r := range refunds {
				amount += r.RefundAmount
				tax += r.TaxAmount
			}
			if amount != wantLine || tax != d.Items[0].LineTax {
				t.Fatalf("行退款税冲回须守恒: %+v amount=%d tax=%d", refunds, amount, tax)
			}
		})
	}
}
func TestTaxRegionSiteIsolationAndDefaultNoTaxPG(t *testing.T) {
	f := newOrderFixture(t)
	ctx := t.Context()
	product, v := f.addProduct(t, "站点税区商品", 10, 30)
	baseline, err := f.orders.CreateOrder(ctx, f.createBaseReq(v, 1))
	if err != nil || baseline.Total != 1000 {
		t.Fatalf("默认无税: %+v %v", baseline, err)
	}
	sites := projectservice.NewSiteService(f.db, nil)
	a, err := sites.CreateSite(ctx, &projectdto.SiteCreateReq{ProjectID: f.projectID, Name: "税站A", Code: "tax-a", PrimaryDomain: "tax-a.example.test"})
	if err != nil {
		t.Fatal(err)
	}
	b, err := sites.CreateSite(ctx, &projectdto.SiteCreateReq{ProjectID: f.projectID, Name: "税站B", Code: "tax-b", PrimaryDomain: "tax-b.example.test"})
	if err != nil {
		t.Fatal(err)
	}
	support.EnableFeatures(t, f.db, f.projectID, a.ID, projectcontract.FeatureTax)
	support.EnableFeatures(t, f.db, f.projectID, b.ID, projectcontract.FeatureTax)
	if err := f.projects.ReloadFeatures(ctx); err != nil {
		t.Fatal(err)
	}
	publishTaxProducts(t, f, a.ID, product)
	publishTaxProducts(t, f, b.ID, product)
	f.orders = orderservice.NewService(orderservice.ServiceDeps{DB: f.db, Features: f.projects, Projects: f.projects, Sites: sites, Product: f.products, Inventory: f.inventory, Guest: f.users})
	for _, r := range []orderdto.TaxRuleSaveReq{{TaxScopeReq: orderdto.TaxScopeReq{ProjectID: f.projectID}, Name: "工程国家税", Country: "CN", Rate: "5", Enabled: true}, {TaxScopeReq: orderdto.TaxScopeReq{ProjectID: f.projectID, SiteID: a.ID}, Name: "本站省税", Country: "CN", Province: "GD", Rate: "10", Enabled: true}} {
		if err := f.orders.SaveTaxRule(ctx, &r); err != nil {
			t.Fatal(err)
		}
	}
	list, err := f.orders.TaxRules(ctx, &orderdto.TaxScopeReq{ProjectID: f.projectID, SiteID: b.ID})
	if err != nil || len(list.Rules) != 1 || list.Rules[0].SiteID != "" {
		t.Fatalf("站点 B 仅有工程通用税率 %+v %v", list, err)
	}
	q := &orderdto.TaxRuleQueryReq{TaxScopeReq: orderdto.TaxScopeReq{ProjectID: f.projectID}, ID: list.Rules[0].ID}
	if rule, err := f.orders.TaxRule(ctx, q); err != nil || rule.Name != "工程国家税" {
		t.Fatalf("工程规则回填错误 %+v %v", rule, err)
	}
	q.SiteID = b.ID
	if _, err := f.orders.TaxRule(ctx, q); err == nil {
		t.Fatal("站点规则查询不得回填工程规则")
	}
	// 管理与访客对显式站点都核验真实投放；两个站点已由正式发布服务建立记录。
	for _, tc := range []struct {
		site, country, province string
		want                    int64
	}{{a.ID, "CN", "GD", 1100}, {b.ID, "CN", "GD", 1050}, {a.ID, "US", "CA", 1000}} {
		req := f.createBaseReq(v, 1)
		req.SourceSiteID = tc.site
		req.Shipping.Country = tc.country
		req.Shipping.Province = tc.province
		made, err := f.orders.CreateAdminOrder(ctx, req)
		if err != nil || made.Total != tc.want {
			t.Fatalf("站点/区域税: %+v => %+v %v", tc, made, err)
		}
	}
	for _, bad := range []orderdto.TaxRuleSaveReq{{TaxScopeReq: orderdto.TaxScopeReq{ProjectID: f.projectID}, Name: "复合", Rate: "10", Compound: true}, {TaxScopeReq: orderdto.TaxScopeReq{ProjectID: f.projectID}, Name: "表达式", Rate: "1/2"}, {TaxScopeReq: orderdto.TaxScopeReq{ProjectID: f.projectID, SiteID: uuid.NewString()}, Name: "跨站", Rate: "10"}} {
		if err := f.orders.SaveTaxRule(ctx, &bad); err == nil {
			t.Fatalf("不支持或站点不属本工程应拒绝: %+v", bad)
		}
	}
}
func TestCouponBatchAtomicReplayConcurrentAndRegionPG(t *testing.T) {
	f := newOrderFixture(t)
	ctx := t.Context()
	_, v := f.addProduct(t, "区域批次商品", 30, 30)
	template := f.addCoupon(t, &orderdto.CouponSaveReq{Code: "regional-template", Name: "区域单次券", DiscountType: "fixed", DiscountValue: 101, AutoApply: true, CouponEligibility: orderdto.CouponEligibility{Countries: []string{"CN"}, Provinces: []string{"CN:广东"}, ExcludedProvinces: []string{"CN:西藏"}}})
	req := orderdto.CouponBatchCreateReq{ProjectID: f.projectID, TemplateID: template.ID, RequestID: uuid.NewString(), Count: 3, Prefix: "TEST-", OperatorID: 1}
	const parallel = 4
	results := make(chan *orderdto.CouponBatchResp, parallel)
	errors := make(chan error, parallel)
	var wg sync.WaitGroup
	for n := 0; n < parallel; n++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			copy := req
			res, err := f.orders.CreateCouponBatch(ctx, &copy)
			results <- res
			errors <- err
		}()
	}
	wg.Wait()
	close(results)
	close(errors)
	for err := range errors {
		if err != nil {
			t.Fatal(err)
		}
	}
	var first *orderdto.CouponBatchResp
	for r := range results {
		if first == nil {
			first = r
		}
		if r.ID != first.ID || len(r.Items) != 3 {
			t.Fatalf("并发同批次回执不一致:%+v", r)
		}
	}
	var count int64
	if err := f.db.Table("coupons").Where("project_id = ?", f.projectID).Count(&count).Error; err != nil || count != 4 {
		t.Fatalf("只生成三张独立券: %d %v", count, err)
	}
	cp, err := f.orders.GetCoupon(ctx, first.Items[0].CouponID)
	if err != nil || cp.AutoApply || cp.MaxUses != 1 || len(cp.Countries) != 1 || len(cp.Provinces) != 1 {
		t.Fatalf("模板规则未冻结或失控发券:%+v %v", cp, err)
	}
	for _, province := range []string{"广东", "西藏"} {
		r := f.createBaseReq(v, 1)
		r.Shipping.Country = "CN"
		r.Shipping.Province = province
		r.CouponCode = cp.Code
		made, err := f.orders.CreateOrder(ctx, r)
		if province == "广东" {
			if err != nil || made.Total != 2899 {
				t.Fatalf("收货区域资格失败:%+v %v", made, err)
			}
		} else if err == nil {
			t.Fatal("排除区域被放行")
		}
	}
	changed := req
	changed.Count = 2
	if _, err := f.orders.CreateCouponBatch(ctx, &changed); err == nil {
		t.Fatal("同标识不同输入必须拒绝")
	}
	bad := req
	bad.RequestID = uuid.NewString()
	bad.Count = 2
	bad.RecipientEmails = []string{"valid@example.invalid", "not-an-email"}
	if _, err := f.orders.CreateCouponBatch(ctx, &bad); err == nil {
		t.Fatal("非法接收人必须整批拒绝")
	}
	csv, err := f.orders.ExportCouponBatch(ctx, &orderdto.CouponBatchQueryReq{ProjectID: f.projectID, ID: first.ID})
	if err != nil || strings.Count(string(csv), "TEST-") != 3 {
		t.Fatalf("批次导出错误:%s %v", csv, err)
	}
	if err := f.orders.DeleteCoupon(ctx, template.ID); err != nil {
		t.Fatal(err)
	}
	replay, err := f.orders.CreateCouponBatch(ctx, &req)
	if err != nil || replay.ID != first.ID || len(replay.Items) != 3 {
		t.Fatalf("模板删除后同批次仍须恢复冻结回执: %+v %v", replay, err)
	}
	if _, err := f.orders.GetCouponBatch(ctx, &orderdto.CouponBatchQueryReq{ProjectID: uuid.NewString(), ID: first.ID}); err == nil {
		t.Fatal("跨工程不可读取批次")
	}
}

func TestTaxRefundNoReturnAndFrozenPostAdjustmentPG(t *testing.T) {
	f := newOrderFixture(t)
	ctx := t.Context()
	_, variant := f.addProduct(t, "税务补差退款", 11, 10)
	if err := f.orders.SaveTaxRule(ctx, &orderdto.TaxRuleSaveReq{TaxScopeReq: orderdto.TaxScopeReq{ProjectID: f.projectID}, Name: "含税", Country: "CN", Rate: "10", PricesIncludeTax: true, Enabled: true}); err != nil {
		t.Fatal(err)
	}
	req := f.createBaseReq(variant, 1)
	req.Shipping.Country = "CN"
	created, err := f.orders.CreateOrder(ctx, req)
	if err != nil {
		t.Fatal(err)
	}
	f.payOrder(t, created.ID)
	if err := f.orders.RefundNoReturn(ctx, &orderdto.RefundNoReturnReq{ProjectID: f.projectID, OrderID: created.ID, Amount: 1, Reason: "已付款补差"}); err != nil {
		t.Fatal(err)
	}
	// 此夹具只进入冻结状态，定向验证冻结后的记账入口，不把仓库履约当作本例证明范围。
	now := time.Now().UTC()
	if err := f.patchOrder(ctx, created.ID, map[string]any{"status": "completed", "frozen_at": now}); err != nil {
		t.Fatal(err)
	}
	if err := f.orders.CreatePostAdjustment(ctx, &orderdto.PostAdjustmentReq{ProjectID: f.projectID, OrderID: created.ID, Kind: "fee", Amount: 1, Reason: "晚到费用"}); err != nil {
		t.Fatal(err)
	}
	var rows []ordermodel.TaxRefundEntity
	if err := f.db.Where("order_id = ?", created.ID).Find(&rows).Error; err != nil || len(rows) != 1 || rows[0].TaxAmount != 9 {
		t.Fatalf("费用类型不能触发退税，首次退款须冲9分:%+v %v", rows, err)
	}
	if err := f.orders.CreatePostAdjustment(ctx, &orderdto.PostAdjustmentReq{ProjectID: f.projectID, OrderID: created.ID, Kind: "refund", Amount: 1, Reason: "晚到退款"}); err != nil {
		t.Fatal(err)
	}
	rows = nil
	if err := f.db.Where("order_id = ?", created.ID).Find(&rows).Error; err != nil {
		t.Fatal(err)
	}
	var refunded, tax int64
	for _, r := range rows {
		refunded += r.RefundAmount
		tax += r.TaxAmount
	}
	if len(rows) != 2 || refunded != 200 || tax != 18 {
		t.Fatalf("两个真实退款入口累计冲税不符:%+v", rows)
	}
	detail, err := f.orders.GetOrder(ctx, &orderdto.GetOrderReq{ProjectID: f.projectID, OrderID: created.ID})
	if err != nil || detail.Head.Total != 1100 || detail.Head.TaxTotal != 100 || detail.Head.TaxRefundedTotal != 18 {
		t.Fatalf("冻结成交与税冲回须分开:%+v %v", detail, err)
	}
}
