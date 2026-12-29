package customerhttp

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	cartcontract "go_wp/internal/module/cart/contract"
	customerdto "go_wp/internal/module/customer/dto"
	ordercontract "go_wp/internal/module/order/contract"
	usercontract "go_wp/internal/module/user/contract"
	"go_wp/pkg/pagination"
	"go_wp/pkg/utils"
	pageview "go_wp/pkg/view"
	"go_wp/pkg/web"
)

type fakeChurnMonitorReader struct {
	churnResp  *ordercontract.CustomerChurnDetailsResp
	failedResp *ordercontract.FailedOrCancelledOrdersResp
	custFailed *ordercontract.CustomerFailedOrdersResp
}

func (f *fakeChurnMonitorReader) CustomerChurnDetails(_ context.Context, _ *ordercontract.CustomerChurnDetailsReq) (*ordercontract.CustomerChurnDetailsResp, error) {
	return f.churnResp, nil
}

func (f *fakeChurnMonitorReader) ListFailedOrCancelledOrders(_ context.Context, _ *ordercontract.FailedOrCancelledOrdersReq) (*ordercontract.FailedOrCancelledOrdersResp, error) {
	return f.failedResp, nil
}

func (f *fakeChurnMonitorReader) ListCustomerFailedOrCancelledOrders(_ context.Context, _ *ordercontract.CustomerFailedOrdersReq) (*ordercontract.CustomerFailedOrdersResp, error) {
	return f.custFailed, nil
}

type fakeAbandonedCartMonitor struct {
	monitorResp *cartcontract.AbandonedMonitorResp
	custResp    *cartcontract.CustomerAbandonedCartsResp
}

func (f *fakeAbandonedCartMonitor) MonitorAbandonedCarts(_ context.Context, _ *cartcontract.AbandonedMonitorReq) (*cartcontract.AbandonedMonitorResp, error) {
	return f.monitorResp, nil
}

func (f *fakeAbandonedCartMonitor) CustomerAbandonedCarts(_ context.Context, _ *cartcontract.CustomerAbandonedCartsReq) (*cartcontract.CustomerAbandonedCartsResp, error) {
	return f.custResp, nil
}

type fakeChurnUsers struct {
	fakeCustomerAdmin
	byIDs map[uint64]*usercontract.CustomerBasic
	all   []*usercontract.CustomerBasic
}

func (f *fakeChurnUsers) ByIDs(_ context.Context, ids []uint64) (map[uint64]*usercontract.CustomerBasic, error) {
	out := make(map[uint64]*usercontract.CustomerBasic, len(ids))
	for _, id := range ids {
		if b, ok := f.byIDs[id]; ok {
			out[id] = b
		}
	}
	return out, nil
}

func (f *fakeChurnUsers) ListAllBasic(_ context.Context, _ usercontract.CustomerBasicFilter) ([]*usercontract.CustomerBasic, error) {
	return f.all, nil
}

func TestCustomerChurnMonitorRendersAllThreeTabs(t *testing.T) {
	allowMonitor := true
	pageview.SetAdminPort(pageview.AdminPort{CanAccess: func(_ *web.Ctx, path, method string) bool {
		return method == http.MethodGet && (path == "/admin/customers/detail" || path == "/admin/orders" || (allowMonitor && path == "/admin/customers/churn"))
	}})
	t.Cleanup(func() { pageview.SetAdminPort(pageview.AdminPort{}) })
	now := time.Date(2026, 6, 15, 10, 0, 0, 0, time.UTC)
	uid := uint64(42)
	oid := uint64(900)

	users := &fakeChurnUsers{
		fakeCustomerAdmin: fakeCustomerAdmin{detail: customerSample()},
		byIDs: map[uint64]*usercontract.CustomerBasic{
			42: {ID: 42, Username: "alice", DisplayName: "艾丽丝", Email: "alice@example.com"},
		},
		all: []*usercontract.CustomerBasic{
			{ID: 77, Username: "bob", DisplayName: "鲍勃", Email: "bob@example.com"},
		},
	}

	churnReader := &fakeChurnMonitorReader{
		churnResp: &ordercontract.CustomerChurnDetailsResp{
			ProjectID: "p1", From: "2025-06-16", To: "2026-06-15", ObservationDate: "2026-06-15",
			Currency: "USD", Total: 1, Page: 1, Limit: 20, Pagination: pagination.NewPage(1, 1, 20),
			TierCounts: map[string]int64{"yellow": 0, "orange": 1, "red": 0, "black": 0},
			Rows: []*ordercontract.CustomerChurnDetailItem{{
				UserID: 42, LastOrderID: 900, LastOrderNo: "SO-CHURN-1",
				LastOrderAt: utils.NewJSONTime(now.AddDate(0, -4, 0)), DaysSinceLast: 120, ChurnTier: "orange",
				HistoryOrderCount: 5, HistoryAmount: 35000, Currency: "USD",
				CustomerName: "Alice", CustomerEmail: "alice@example.com", CustomerPhone: "+1-555-0199",
			}},
		},
		failedResp: &ordercontract.FailedOrCancelledOrdersResp{
			ProjectID: "p1", From: "2026-05-17", To: "2026-06-15", Status: "",
			FailedCount: 1, CancelledCount: 1, AllCount: 2, Total: 2, Page: 1, Limit: 20,
			Pagination: pagination.NewPage(2, 1, 20),
			Rows: []*ordercontract.FailedOrCancelledOrderItem{
				{
					OrderID: 901, OrderNo: "SO-FAIL-1", UserID: &uid,
					CustomerName: "艾丽丝", CustomerEmail: "alice@example.com", CustomerPhone: "+1-555-0199",
					Status: "failed", CancelReason: "card_declined", Total: 12900, Currency: "USD",
					CreatedAt: utils.NewJSONTime(now),
				},
				{
					OrderID: 902, OrderNo: "SO-CANCEL-1", UserID: nil,
					CustomerName: "游客甲", CustomerEmail: "guest@example.com", CustomerPhone: "+1-555-0188",
					Status: "cancelled", CancelReason: "buyer_cancelled", Total: 8900, Currency: "USD",
					CreatedAt: utils.NewJSONTime(now),
				},
			},
		},
		custFailed: &ordercontract.CustomerFailedOrdersResp{
			Total: 1,
			Rows: []*ordercontract.FailedOrCancelledOrderItem{{
				OrderID: 901, OrderNo: "SO-FAIL-1", UserID: &uid,
				Status: "failed", CancelReason: "card_declined", Total: 12900, Currency: "USD",
				CreatedAt: utils.NewJSONTime(now),
			}},
		},
	}

	cartReader := &fakeAbandonedCartMonitor{
		monitorResp: &cartcontract.AbandonedMonitorResp{
			ProjectID: "p1", Total: 2, Page: 1, Limit: 20, Pagination: pagination.NewPage(2, 1, 20),
			Stats: map[string]int64{"active": 1, "abandoned": 2, "completed": 1, "recovered": 1},
			Rows: []*cartcontract.AbandonedMonitorItem{
				{
					ID: "snap-1", VisitorKey: "vis-bob", Email: "bob@example.com",
					LineCount: 2, ItemCount: 3, Total: 15800, Currency: "USD", Status: "abandoned",
					LastActiveAt: utils.NewJSONTime(now), RecoveryCouponCode: "RECOVER-BOB",
					RecoveryLogCount: 2, LastOrderID: &oid,
				},
				{
					ID: "snap-2", VisitorKey: "vis-anon", Email: "stranger@example.com",
					LineCount: 1, ItemCount: 1, Total: 4900, Currency: "USD", Status: "abandoned",
					LastActiveAt: utils.NewJSONTime(now),
				},
			},
		},
		custResp: &cartcontract.CustomerAbandonedCartsResp{
			Rows: []*cartcontract.AbandonedMonitorItem{{
				ID: "snap-alice", VisitorKey: "vis-alice", Email: "alice@example.com", UserID: &uid,
				LineCount: 1, ItemCount: 2, Total: 9900, Currency: "USD", Status: "abandoned",
				LastActiveAt: utils.NewJSONTime(now), RecoveryCouponCode: "RECOVER-ALICE", RecoveryLogCount: 1,
			}},
		},
	}

	// 只走模块构造，监控的两个读口必须在第一次请求前就绪。
	module := NewCustomerModule(CustomerDeps{
		Users:          users,
		Projects:       fakeProjects{items: detailProjects()},
		Orders:         customerTestOrders{CustomerOrderSummaryReader: fakeOrderSummaryReader{res: detailSummary()}},
		ChurnMonitor:   churnReader,
		AbandonedCarts: cartReader,
	})
	h := module.handle
	engine := newCustomerTestEngine(h)
	engine.Group("").Page().GET("/admin/customers/churn", h.CustomerChurnPage)
	if err := engine.Group("/admin/customers").BindViews(); err != nil {
		t.Fatal(err)
	}

	cases := []struct {
		url   string
		wants []string
	}{
		{
			url:   "/admin/customers/churn?project=p1&tab=churn",
			wants: []string{"艾丽丝", "+1-555-0199", "SO-CHURN-1", "120", "USD 350.00", "/admin/customers/detail?id=42"},
		},
		{
			url:   "/admin/customers/churn?project=p1&tab=failed",
			wants: []string{"SO-FAIL-1", "card_declined", "+1-555-0199", "SO-CANCEL-1", "buyer_cancelled", "游客下单", "已建档客户", "USD 129.00"},
		},
		{
			url:   "/admin/customers/churn?project=p1&tab=abandoned",
			wants: []string{"鲍勃", "已建档客户", "vis-anon", "弃购未建档", "RECOVER-BOB", "USD 158.00"},
		},
		{
			url:   "/admin/customers/detail?id=42&project=p1",
			wants: []string{"最近失败 / 取消订单", "SO-FAIL-1", "card_declined", "关联弃购记录", "vis-alice", "RECOVER-ALICE"},
		},
	}
	for _, tc := range cases {
		rec := httptest.NewRecorder()
		engine.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, tc.url, nil))
		if rec.Code != http.StatusOK {
			t.Fatalf("%s 返回 HTTP %d: %s", tc.url, rec.Code, rec.Body.String())
		}
		body := rec.Body.String()
		for _, want := range tc.wants {
			if !strings.Contains(body, want) {
				t.Errorf("%s 渲染结果缺少 %q", tc.url, want)
			}
		}
	}

	allowMonitor = false
	denied := httptest.NewRecorder()
	engine.ServeHTTP(denied, httptest.NewRequest(http.MethodGet, "/admin/customers/detail?id=42&project=p1", nil))
	if denied.Code != http.StatusOK || strings.Contains(denied.Body.String(), "SO-FAIL-1") || strings.Contains(denied.Body.String(), "RECOVER-ALICE") {
		t.Fatal("缺少流失监控权限时不得泄漏订单与弃购详情")
	}
	// 验证具备抽屉访问权限时渲染挽回记录抽屉触发器
	view, err := h.churn.BuildMonitor(context.Background(), nil)
	if err != nil {
		t.Fatalf("BuildMonitor 默认调用失败: %v", err)
	}
	if view.Tab != "churn" {
		t.Fatalf("默认视角应为 churn，实际 %q", view.Tab)
	}
	abandView, err := h.churn.BuildMonitor(context.Background(), &customerdto.CustomerChurnPageQuery{Project: "p1", Tab: "abandoned"})
	if err != nil {
		t.Fatalf("BuildMonitor abandoned 失败: %v", err)
	}
	layout := customerTestLayoutData(abandView)
	layout["resource"] = func(u, _ string) *pageview.Resource { return &pageview.Resource{URL: u} }
	abandHTML := renderCustomerAdminTemplate(t, "admin/user/customer_churn.html", layout)
	for _, want := range []string{"/admin/cart/abandoned/logs", "snapshotId=snap-1", "挽回记录 (2)"} {
		if !strings.Contains(abandHTML, want) {
			t.Errorf("带权限渲染弃购视角缺少 %q", want)
		}
	}
}
