package templates

import (
	"strings"
	"testing"

	"go_wp/pkg/view"
)

// 采购概览改 tabs_shell + 按需懒加载后：首屏输出概览统计与未结账单 widget 外壳，
// 未结账单组件单独渲染账单行与直达付款抽屉按钮。
func TestPurchaseOverviewRendersUnpaidBillsTab(t *testing.T) {
	bills := []any{map[string]any{
		"ID": "bill-1", "BillNo": "B-1", "SourceID": "src-1", "SourceName": "供应商A",
		"OrderID": "order-1", "Currency": "CNY", "Amount": 500.0, "PaidAmount": 100.0,
		"UnpaidAmount": 400.0, "BookedAt": "2026-01-02", "DueAt": "2026-02-01",
		"OverdueDays": 5, "Status": "overdue",
	}}
	data := map[string]any{
		"SelectedProject": "proj-1",
		"Projects":        []any{map[string]any{"ID": "proj-1", "Name": "工程A"}},
		"From":            "2026-01-01",
		"To":              "2026-01-31",
		"canAccess":       func(string, ...string) bool { return true },
		"Stats": map[string]any{
			"PeriodPurchaseBase": 1000.0, "PayableTotal": 800.0, "DueSoon": 200.0,
			"Overdue": 300.0, "PayableOver30": 100.0, "PayableOver60": 100.0,
			"PayableOver90": 100.0, "FXDiffTotal": 1.5,
			"SupplierShares": []any{map[string]any{"SupplierName": "供应商A", "Amount": 500.0, "SharePct": 50.0}},
			"SKUPriceSpread": []any{map[string]any{"SKUCode": "SKU-1", "MinPrice": 9.0, "MaxPrice": 12.0, "LastPrice": 10.0}},
		},
	}
	out, err := render(t, groupDSet(t), "admin/overview/purchase_overview.html", data, groupDRenderScope())
	if err != nil {
		t.Fatalf("渲染采购概览失败: %v", err)
	}
	for _, want := range []string{
		"data-tabs",
		"未结与逾期账单",
		`id="po-ov-bills-widget"`,
		`data-read-trigger="tab"`,
		`/admin/inventory/purchases/overview/bills?project=proj-1`,
	} {
		if !strings.Contains(out, want) {
			t.Fatalf("采购概览缺少 %q", want)
		}
	}
	// 概览页签里不该再出现出库语义词条（曾错用 ovNoOut）。
	if strings.Contains(out, "本周期还没有出库记录") {
		t.Fatal("采购概览不该复用出库空态文案")
	}

	billsOut, err := render(t, groupDSet(t), "admin/overview/components/purchase_overview_bills.html", map[string]any{
		"SelectedProject": "proj-1",
		"UnpaidBills":     bills,
		"canAccess":       func(string, ...string) bool { return true },
		"resource": func(u, m string) *view.Resource {
			if m == "GET" {
				return &view.Resource{URL: u, Title: u}
			}
			return nil
		},
	}, groupDRenderScope())
	if err != nil {
		t.Fatalf("渲染采购未结账单片段失败: %v", err)
	}
	for _, want := range []string{
		"未结与逾期账单",
		"B-1",
		"400.00",
		"登记付款",
		"/admin/inventory/purchases/payment-form",
		"billId=bill-1",
		"逾期",
	} {
		if !strings.Contains(billsOut, want) {
			t.Fatalf("采购未结账单片段缺少 %q", want)
		}
	}
}
