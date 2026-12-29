package overviewhttp

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	overviewdto "go_wp/internal/module/overview/dto"
	projectcontract "go_wp/internal/module/project/contract"
	projectdto "go_wp/internal/module/project/dto"
	purchasecontract "go_wp/internal/module/purchase/contract"
	pageview "go_wp/pkg/view"
	"go_wp/pkg/web"
	"go_wp/pkg/web/webtest"
)

type stubProjectLister struct {
	projectcontract.ProjectLister
	list []projectdto.ProjectResp
}

func (s stubProjectLister) List(context.Context) ([]projectdto.ProjectResp, error) {
	return s.list, nil
}

type stubPurchaseReader struct {
	stats *purchasecontract.PurchaseOverviewStats
	bills []purchasecontract.UnpaidBill
	err   error
}

func (s stubPurchaseReader) PurchaseOverview(context.Context, string, string, string) (*purchasecontract.PurchaseOverviewStats, error) {
	return s.stats, s.err
}

func (s stubPurchaseReader) PurchaseOverviewUnpaidBills(context.Context, string) ([]purchasecontract.UnpaidBill, error) {
	return s.bills, s.err
}

// TestCMS003ReadPurchaseStatsDistinguishesEmptyMissingAndError 覆盖采购概览四种语义：
// 无工程→空统计无错误；缺读口→错误且 500；读口报错→错误且 500；正常数据→原样返回。
func TestCMS003ReadPurchaseStatsDistinguishesEmptyMissingAndError(t *testing.T) {
	q := &overviewdto.OverviewQuery{From: "2026-12-01", To: "2026-12-21"}

	// 场景 1：未选择工程 → 允许返回空统计，不报错。
	{
		rec := httptest.NewRecorder()
		c := webtest.Context(httptest.NewRequest(http.MethodGet, "/admin/purchase/overview", nil), rec)
		h := &overviewHandle{}
		stats, err := h.readPurchaseStats(c, "", q)
		if err != nil {
			t.Fatalf("未选择工程不应报错，实际 %v", err)
		}
		if stats == nil {
			t.Fatal("未选择工程应返回非 nil 空统计")
		}
	}

	// 场景 2：已选工程但缺少采购读口 → 必须报错，页面走错误出口（500）。
	{
		rec := httptest.NewRecorder()
		c := webtest.Context(httptest.NewRequest(http.MethodGet, "/admin/purchase/overview?project=p1", nil), rec)
		h := &overviewHandle{
			projects: stubProjectLister{list: []projectdto.ProjectResp{{ID: "p1", Name: "P1"}}},
			purchase: nil,
		}
		if _, err := h.readPurchaseStats(c, "p1", q); err == nil {
			t.Fatal("已选工程但缺少采购统计读口时必须返回错误")
		}
		r := web.New(nil)
		pageview.InstallOnRouter(r)
		r.Scene("overview").GET("/admin/purchase/overview", h.PurchaseOverviewPage)
		r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/admin/purchase/overview?project=p1", nil))
		if rec.Code != http.StatusInternalServerError {
			t.Fatalf("缺采购读口时页面应返回 500，实际 %d %s", rec.Code, rec.Body.String())
		}
	}

	// 场景 3：已选工程但查库出错 → 必须透传错误，页面走错误出口（500）。
	{
		wantErr := errors.New("purchase db boom")
		rec := httptest.NewRecorder()
		c := webtest.Context(httptest.NewRequest(http.MethodGet, "/admin/purchase/overview?project=p1", nil), rec)
		h := &overviewHandle{
			projects: stubProjectLister{list: []projectdto.ProjectResp{{ID: "p1", Name: "P1"}}},
			purchase: stubPurchaseReader{err: wantErr},
		}
		if _, err := h.readPurchaseStats(c, "p1", q); !errors.Is(err, wantErr) {
			t.Fatalf("期望透传错误 %v，实际 %v", wantErr, err)
		}
		r := web.New(nil)
		pageview.InstallOnRouter(r)
		r.Scene("overview").GET("/admin/purchase/overview", h.PurchaseOverviewPage)
		r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/admin/purchase/overview?project=p1", nil))
		if rec.Code != http.StatusInternalServerError {
			t.Fatalf("采购查询失败时页面应返回 500，实际 %d %s", rec.Code, rec.Body.String())
		}
	}

	// 场景 4：正常统计数据 → 原样返回。
	{
		want := &purchasecontract.PurchaseOverviewStats{PeriodPurchaseBase: 1234.5}
		rec := httptest.NewRecorder()
		c := webtest.Context(httptest.NewRequest(http.MethodGet, "/admin/purchase/overview?project=p1", nil), rec)
		h := &overviewHandle{purchase: stubPurchaseReader{stats: want}}
		got, err := h.readPurchaseStats(c, "p1", q)
		if err != nil {
			t.Fatalf("正常读口不应报错，实际 %v", err)
		}
		if got.PeriodPurchaseBase != 1234.5 {
			t.Fatalf("期望 PeriodPurchaseBase=1234.5，实际 %v", got.PeriodPurchaseBase)
		}
	}

	// 场景 5：未结账单懒加载 Tab 正常返回明细。
	{
		wantBills := []purchasecontract.UnpaidBill{{ID: "b1", BillNo: "BILL-1", UnpaidAmount: 99}}
		rec := httptest.NewRecorder()
		c := webtest.Context(httptest.NewRequest(http.MethodGet, "/admin/inventory/purchases/overview/bills?project=p1", nil), rec)
		h := &overviewHandle{purchase: stubPurchaseReader{bills: wantBills}}
		got, err := h.readPurchaseUnpaidBills(c, "p1")
		if err != nil {
			t.Fatalf("未结账单读口不应报错，实际 %v", err)
		}
		if len(got) != 1 || got[0].BillNo != "BILL-1" {
			t.Fatalf("期望返回 BILL-1，实际 %+v", got)
		}
	}
}
