package aiservice

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	aidto "go_wp/internal/module/ai/dto"
	aienums "go_wp/internal/module/ai/enums"
	json "go_wp/pkg/jsonx"
)

type operationFixture struct {
	t      *testing.T
	site   string
	calls  []string
	revoke string
	modify func(string, map[string]any)
}

func (*operationFixture) Specs() []aidto.ToolSpec { return nil }
func (f *operationFixture) Run(ctx context.Context, uid int64, tool, args string) (ToolRunResult, error) {
	var a callAPIArgs
	if json.Unmarshal([]byte(args), &a) != nil || a.Method != "GET" || tool != "call_api" || uid != 7 || a.ProjectID != "p" || toolExecutionModeFromContext(ctx) != ExecModeReadOnly || ctx.Value(overviewKey{}) != (overviewScope{7, "p", f.site}) {
		f.t.Fatalf("越权或参数错误 %q %q", tool, args)
	}
	f.calls = append(f.calls, a.Path)
	if a.Path == f.revoke {
		return ToolRunResult{Status: aienums.ToolCallStatusForbidden, Text: "private"}, nil
	}
	from, to := a.Query["from"], a.Query["to"]
	data := map[string]any{"projectId": "p", "from": from, "to": to, "customer": "private"}
	switch a.Path {
	case "/api/v1/orders/metrics/daily":
		start, _ := time.Parse(time.DateOnly, from.(string))
		points := []any{}
		for i := 0; i < 14; i++ {
			n := 0
			if i == 1 {
				n = 8
			}
			if i == 8 {
				n = 2
			}
			points = append(points, map[string]any{"day": start.AddDate(0, 0, i).Format(time.DateOnly), "orderCount": n, "paidOrderCount": n, "netSales": n * 1234})
		}
		data["sourceSiteId"], data["currency"], data["points"] = f.site, "USD", points
	case "/api/v1/analytics/summary":
		n := 10
		if to == time.Now().UTC().AddDate(0, 0, -1).Format(time.DateOnly) {
			n = 4
		}
		data["siteId"], data["total"], data["visitors"], data["visitorsMetric"] = f.site, n, n, "unique"
		data["daily"] = []any{map[string]any{"day": from, "views": n, "visitors": n}}
	case "/api/v1/inventory/alerts":
		data["total"], data["outOfStock"], data["lowStock"], data["alert"] = 10, 2, 1, 3
	case "/api/v1/seo/audit":
		data["indexing"] = map[string]any{"HasSnapshot": true, "ReportDate": "2025-03-14", "Total": 20, "Indexed": 15, "NotIndexed": 5}
	case "/api/v1/products":
		v, ok := projectList(a.Path, []byte(`{"code":200,"data":[{"id":"a","name":"private","status":"draft"},{"id":"b","status":"published"}]}`))
		return ToolRunResult{Status: aienums.ToolCallStatusOK, Text: v, projectedList: ok}, nil
	default:
		f.t.Fatalf("未知接口 %s", a.Path)
	}
	if f.modify != nil {
		f.modify(a.Path, data)
	}
	v, _ := json.Marshal(data)
	return ToolRunResult{Status: aienums.ToolCallStatusOK, Text: fmt.Sprintf(`{"code":200,"data":%s}`, v)}, nil
}

func TestOperationsScanScopeAndEvidence(t *testing.T) {
	f := &operationFixture{t: t}
	signals := scanOperations(t.Context(), f, 7, "p", "")
	if len(signals) != 9 || len(f.calls) != 6 {
		t.Fatal(f.calls, len(signals))
	}
	b, _ := json.Marshal(signals)
	if strings.Contains(string(b), "private") {
		t.Fatal("泄漏原始数据")
	}
	all := map[string]OperationSignal{}
	for _, s := range signals {
		if !s.HasValue || s.Status != "success" || !s.Actionable || s.From == "" || s.To == "" || s.Advice == "" || s.Priority == "normal" {
			t.Fatal(s)
		}
		all[s.Metric] = s
	}
	if s := all["netSalesCents"]; s.Currency != "USD" || s.Value != 2468 || s.Previous != 9872 || s.Direction != "down" || s.Percent != -75 || !s.HasPercent || s.Difference != -7404 {
		t.Fatal(s)
	}
	if all["notIndexed"].Sample != 20 || all["draftProducts"].Value != 1 || all["outOfStock"].Value != 2 || all["lowStock"].Value != 1 || all["visitors"].Unit != "unique" {
		t.Fatal(all)
	}
	f.site = "s"
	f.calls = nil
	f.revoke = "/api/v1/orders/metrics/daily"
	for _, s := range scanOperations(t.Context(), f, 7, "p", "s") {
		want := "skipped"
		switch s.Source {
		case "orders":
			want = "forbidden"
		case "analytics":
			want = "success"
		}
		if s.Status != want || want != "success" && (s.HasValue || s.HasPrevious || s.Actionable) {
			t.Fatal(s)
		}
	}
	if len(f.calls) != 3 {
		t.Fatal(f.calls)
	}
	f.site = ""
	f.calls = nil
	f.revoke = "/api/v1/inventory/alerts"
	if s := rescanOperation(t.Context(), f, 7, "p", "", "outOfStock"); s.Status != "forbidden" || s.HasValue || len(f.calls) != 1 {
		t.Fatal(s, f.calls)
	}
	if s := rescanOperation(t.Context(), f, 7, "p", "", "../bad"); s.HasValue || len(f.calls) != 1 {
		t.Fatal(s, f.calls)
	}
}

func TestOperationsScanZeroMissingAndScope(t *testing.T) {
	check := func(metric, status string, modify func(string, map[string]any)) OperationSignal {
		t.Helper()
		f := &operationFixture{t: t, modify: modify}
		s := rescanOperation(t.Context(), f, 7, "p", "", metric)
		if s.Status != status || s.HasValue != (status == "success") || status != "success" && (s.HasPrevious || s.Actionable || s.HasSample || s.HasDifference || s.HasPercent) {
			t.Fatalf("指标 %s 状态 %s %+v", metric, status, s)
		}
		return s
	}
	zeroSales := func(_ string, data map[string]any) {
		for _, raw := range data["points"].([]any) {
			d := raw.(map[string]any)
			d["orderCount"], d["paidOrderCount"], d["netSales"] = 0, 0, 0
		}
	}
	if s := check("orders", "empty", zeroSales); s.Advice != "collectSales" {
		t.Fatal(s)
	}
	if s := check("views", "empty", func(_ string, d map[string]any) { d["total"], d["visitors"], d["daily"] = 0, 0, []any{} }); s.Advice != "collectTraffic" {
		t.Fatal(s)
	}
	if s := check("notIndexed", "empty", func(_ string, d map[string]any) { d["indexing"] = map[string]any{"HasSnapshot": false} }); s.Advice != "collectIndex" {
		t.Fatal(s)
	}
	for _, metric := range []string{"outOfStock", "lowStock"} {
		if s := check(metric, "empty", func(_ string, d map[string]any) { d["total"], d["alert"], d["outOfStock"], d["lowStock"] = 0, 0, 0, 0 }); s.Advice != "trackStock" {
			t.Fatal(s)
		}
		if s := check(metric, "success", func(_ string, d map[string]any) { d["alert"], d["outOfStock"], d["lowStock"] = 0, 0, 0 }); s.Value != 0 || s.Actionable || s.Advice != "watch" {
			t.Fatal(s)
		}
	}
	down := check("netSalesCents", "success", func(_ string, d map[string]any) {
		p := d["points"].([]any)[8].(map[string]any)
		p["orderCount"], p["paidOrderCount"], p["netSales"] = 0, 0, 0
	})
	if down.Direction != "down" || !down.Actionable || down.Value != 0 || down.Percent != -100 || !down.HasPrevious || down.Priority != "high" {
		t.Fatal(down)
	}
	up := check("orders", "success", func(_ string, d map[string]any) {
		p := d["points"].([]any)[1].(map[string]any)
		p["orderCount"], p["paidOrderCount"], p["netSales"] = 0, 0, 0
	})
	if up.HasPercent || !up.HasPrevious || up.Direction != "up" || up.Previous != 0 || up.Actionable {
		t.Fatal(up)
	}
	mixed := check("visitors", "success", func(_ string, d map[string]any) {
		if d["total"] == 10 {
			d["visitorsMetric"] = "visitor_days"
		}
	})
	if mixed.HasPrevious || mixed.HasPercent || mixed.HasDifference || mixed.Direction != "" || mixed.Value != 4 || mixed.Actionable {
		t.Fatal(mixed)
	}
	check("views", "failed", func(_ string, d map[string]any) { d["siteId"] = "other" })
	check("views", "failed", func(_ string, d map[string]any) {
		if d["total"] == 10 {
			delete(d, "total")
		}
	})
	check("paidOrders", "failed", func(_ string, d map[string]any) { delete(d["points"].([]any)[0].(map[string]any), "paidOrderCount") })
	check("netSalesCents", "failed", func(_ string, d map[string]any) { d["currency"] = "USD+CNY" })
	check("notIndexed", "failed", func(_ string, d map[string]any) { d["projectId"] = "other" })
	check("outOfStock", "failed", func(_ string, d map[string]any) { d["alert"] = 0 })
	check("lowStock", "failed", func(_ string, d map[string]any) { delete(d, "total") })
	check("orders", "failed", func(_ string, d map[string]any) { d["sourceSiteId"] = "other" })
	f := &operationFixture{t: t}
	ctx := WithOverview(t.Context(), 7, "p", "selected")
	for _, s := range scanOperations(ctx, f, 7, "p", "") {
		if s.Status != "forbidden" || s.HasValue || len(f.calls) != 0 {
			t.Fatal("扩大站点范围", s, f.calls)
		}
	}
}

func TestOperationsScanProductCoverage(t *testing.T) {
	for _, n := range []int{0, 1, 50, 51} {
		items := make([]string, n)
		for i := range items {
			items[i] = fmt.Sprintf(`{"id":"%d","status":"draft"}`, i)
		}
		body := `{"code":200,"data":[` + strings.Join(items, ",") + `]}`
		out, ok := projectList(operationProducts, []byte(body))
		if !ok {
			out = body
		}
		s := OperationSignal{Metric: "draftProducts", Status: "failed", Priority: "normal"}
		s.fromProducts(ToolRunResult{Text: out, projectedList: ok}, "2026-03-04")
		if n == 0 {
			if s.Status != "empty" || s.Advice != "addProducts" || s.HasValue {
				t.Fatal(s)
			}
			continue
		}
		if s.Status != "success" || s.Partial != (n > 50) || s.Value != int64(min(n, 50)) || s.Value != s.Sample || s.Actionable != (n <= 50) {
			t.Fatal(n, s)
		}
	}
}

func TestOperationsScanRiskThresholds(t *testing.T) {
	for _, test := range []struct {
		before, after int64
		priority      string
	}{
		{100001, 80001, "normal"}, // 展示值四舍五入后为 -20%，实际降幅尚未达到阈值。
		{100, 80, "medium"},
		{100, 50, "high"},
		{2, 1, "medium"},
		{1, 0, "high"},
	} {
		r := businessReport{SalesStatus: aienums.ToolCallStatusOK, Current: businessPeriod{Sales: &saleMetrics{Orders: test.after}}, Previous: businessPeriod{Sales: &saleMetrics{Orders: test.before}}}
		r.comparePeriods()
		s := OperationSignal{Metric: "orders", Source: "orders", Priority: "normal"}
		s.fromReport(r)
		if s.Priority != test.priority || s.Actionable != (test.priority != "normal") {
			t.Errorf("前期 %d 现期 %d 分级错误 %+v", test.before, test.after, s)
		}
	}
	r := businessReport{SalesStatus: aienums.ToolCallStatusOK, Current: businessPeriod{Sales: &saleMetrics{Orders: 4}}, Previous: businessPeriod{Sales: &saleMetrics{}}}
	r.comparePeriods()
	s := OperationSignal{Metric: "paidOrders", Source: "orders", Priority: "normal"}
	s.fromReport(r)
	if s.Status != "success" || s.Value != 0 || !s.HasValue || s.Priority != "high" || s.Advice != "checkPayment" || s.HasPercent {
		t.Fatal(s)
	}
}

func TestOperationsScanCancelled(t *testing.T) {
	f := &operationFixture{t: t}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	for _, signal := range scanOperations(ctx, f, 7, "p", "") {
		if signal.Status != "failed" || signal.HasValue || signal.Actionable {
			t.Fatal(signal)
		}
	}
	if len(f.calls) > 0 {
		t.Fatal("取消后仍继续查询", f.calls)
	}
}
