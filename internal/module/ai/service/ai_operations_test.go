package aiservice

import (
	"testing"
	"time"

	aimodel "go_wp/internal/module/ai/model"
)

func TestOperationComparison(t *testing.T) {
	now := time.Date(2026, 5, 20, 10, 0, 0, 0, time.UTC)
	handled := now.AddDate(0, 0, -8)
	base := OperationSignal{Metric: "netSalesCents", Source: "orders", Goal: "increase", Status: "success", HasValue: true, Unit: "cents", Currency: "CNY", Value: 100, From: "2026-05-05", To: "2026-05-11"}
	current := base
	current.From, current.To = "2026-05-13", "2026-05-19"
	due := recheckAfter(base, &handled)
	if due == nil || !due.Equal(now.Truncate(24*time.Hour)) {
		t.Fatal("七个完整 UTC 日等待期错误")
	}
	for _, tc := range []struct {
		value int64
		want  string
	}{{100, "unchanged"}, {101, "improved"}, {0, "worse"}} {
		current.Value = tc.value
		if state, _ := compareOperation(base, current, handled, now); state != tc.want {
			t.Fatalf("%d: %s", tc.value, state)
		}
	}
	for _, change := range []func(*OperationSignal){
		func(s *OperationSignal) { s.Currency = "USD" },
		func(s *OperationSignal) { s.Partial = true },
		func(s *OperationSignal) { s.Status = "forbidden" },
		func(s *OperationSignal) { s.Unit = "orders" },
		func(s *OperationSignal) { s.HasValue = false },
		func(s *OperationSignal) { s.Goal = "decrease" },
		func(s *OperationSignal) { s.From = "2026-05-14" },
		func(s *OperationSignal) { s.From, s.To = "2026-05-12", "2026-05-18" },
		func(s *OperationSignal) { s.From, s.To = "2026-05-14", "2026-05-20" },
	} {
		other := current
		change(&other)
		if state, _ := compareOperation(base, other, handled, now); state != "incomparable" {
			t.Fatal("口径、周期或权限变化后仍得结论")
		}
	}
	current = OperationSignal{Source: "inventory", Metric: "outOfStock", Unit: "stockRows", Status: "success", HasValue: true, Value: 2, Goal: "decrease", From: "2026-05-20", To: "2026-05-20"}
	base = current
	base.Value = 6
	if state, _ := compareOperation(base, current, now, now); state != "improved" {
		t.Fatal("库存应可立即复查")
	}
	base.Source, current.Source = "seo", "seo"
	current.From, current.To = "2026-05-19", "2026-05-19"
	if state, _ := compareOperation(base, current, now, now); state != "incomparable" {
		t.Fatal("过期的收录快照不能充当已处理后结果")
	}
}

func TestOperationToolBoundaries(t *testing.T) {
	op := operationBinding{Scope: aimodel.ToolScope{ProjectID: "p"}, Mode: "preview", Kind: "discount", Body: map[string]any{"name": "首购九折", "percentOff": 10, "firstOrder": true}, Current: OperationSignal{Source: "orders", Status: "success", HasValue: true, Actionable: true}}
	const valid = `{}`
	if !op.validCall("call_api", valid) {
		t.Fatal("合法预演未通过")
	}
	for _, raw := range []string{"", "null", `{"body":{}}`, `{"name":"其他"}`, `{"path":"/api/v1/mail/drafts"}`, `{"projectId":"p"}`, `{"dryRun":false}`} {
		if op.validCall("call_api", raw) {
			t.Fatalf("模型覆盖用户参数 %s", raw)
		}
	}
	if op.validCall("business_analysis", valid) {
		t.Fatal("越界工具")
	}
	op.Scope.SiteID = "s"
	if op.validCall("call_api", valid) {
		t.Fatal("站点不得代操作工程折扣")
	}
	op.Scope.SiteID = ""
	op.Current.Actionable = false
	if op.validCall("call_api", valid) {
		t.Fatal("订单恢复后仍能预演")
	}
}

func TestOperationLockedFields(t *testing.T) {
	const id = "e9308aaa-c980-4bbc-9728-766757a41977"
	const item = `"productId":"` + id + `"`
	const purchase = `"code":"PO-01","sourceId":"` + id + `","warehouseId":"` + id + `","skuCode":"ABC","currency":"CNY"`
	for kind, body := range map[string]string{
		"purchase": `{` + purchase + `,"quantity":1000000,"unitPrice":"1.51"}`,
		"discount": `{"name":"专属","percentOff":99,"firstOrder":false}`,
		"product":  `{` + item + `,"subtitle":"春播上新"}`,
		"seo":      `{` + item + `,"seoTitle":"春播","seoDescription":"种植小贴士"}`,
	} {
		got, e := parseOperationBody(kind, body)
		if e != nil || len(got) == 0 {
			t.Fatalf("%s 合规输入错误 %v", kind, e)
		}
		if _, e = parseOperationBody(kind, body[:len(body)-1]+`,"projectId":"other"}`); e == nil {
			t.Fatal("允许越权工程参数")
		}
	}
	for _, bad := range [][2]string{
		{"purchase", `{` + purchase + `,"quantity":0,"unitPrice":"1.50"}`},
		{"purchase", `{` + purchase + `,"quantity":1,"unitPrice":1.50}`},
		{"purchase", `{` + purchase + `,"quantity":1,"unitPrice":"1.501"}`},
		{"purchase", `{` + purchase + `,"quantity":1.00000000000000001,"unitPrice":"1.50"}`},
		{"purchase", `{` + purchase + `,"quantity":1000000,"unitPrice":"10000.00"}`},
		{"discount", `{"name":"一","name":"二","firstOrder":true,"percentOff":1}`},
		{"discount", `{"name":"一","firstOrder":null,"percentOff":1}`},
		{"discount", `{"name":"一","firstOrder":false,"percentOff":100}`},
		{"product", `{` + item + `,"subtitle":" <b>标签"}`},
		{"product", `{` + item + `,"subtitle":"标题","revision":"自选版本"}`},
		{"seo", `{` + item + `,"seoTitle":"新标题","seoDescription":""}`},
		{"seo", `{` + item + `,"subtitle":"越权文案"}`},
		{"mail", `{"subject":"全球活动"}`},
	} {
		if _, e := parseOperationBody(bad[0], bad[1]); e == nil {
			t.Fatalf("接受了无效的 %s 输入 %s", bad[0], bad[1])
		}
	}
}

func TestOperationContributionScopes(t *testing.T) {
	rows := []OperationRow{
		{Signal: OperationSignal{Source: "orders", Metric: "orders", Status: "success"}},
		{Signal: OperationSignal{Source: "orders", Metric: "netSalesCents", Status: "empty"}},
		{Signal: OperationSignal{Source: "seo", Metric: "notIndexed", Status: "forbidden"}},
		{Signal: OperationSignal{Source: "inventory", Metric: "outOfStock", Status: "success"}},
	}
	outcomes := []aimodel.OperationOutcome{
		{Source: "orders", Metric: "orders", Expert: "analyst", Comparison: "improved", Count: 2},
		{Source: "orders", Metric: "netSalesCents", Expert: "analyst", Comparison: "improved", Count: 1},
		{Source: "orders", Metric: "orders", Expert: "analyst", Comparison: "unchanged", Count: 4},
		{Source: "orders", Metric: "orders", Expert: "analyst", Comparison: "worse", Count: 5},
		{Source: "orders", Metric: "orders", Expert: "analyst", Comparison: "incomparable", Count: 6},
		{Source: "orders", Metric: "orders", Comparison: "unchanged", Count: 1},
		{Source: "seo", Metric: "notIndexed", Expert: "analyst", Comparison: "improved", Count: 10},
		{Source: "inventory", Metric: "outOfStock", Expert: "analyst", Comparison: "improved", Count: 10},
		{Source: "orders", Metric: "outOfStock", Expert: "analyst", Comparison: "improved", Count: 10},
	}
	got := operationContributions(outcomes, rows, map[string]bool{"orders": true, "seo": true})
	if len(got) != 2 || got[0] != (OperationContribution{Expert: "analyst", Improved: 3, Unchanged: 4, Worse: 5, Incomparable: 6}) || got[1] != (OperationContribution{Unchanged: 1}) {
		t.Fatalf("归因或权限范围错误 %+v", got)
	}
}

func TestOperationPeriodRequiresCanonicalUTCDate(t *testing.T) {
	for _, tc := range []struct {
		from, to string
		valid    bool
	}{
		{"2024-02-29", "2024-03-31", true},
		{"2024-02-29", "2024-04-01", false},
		{"2025-02-29", "2025-03-01", false},
		{"2026-01-02", "2026-01-01", false},
		{" 2026-01-01", "2026-01-02", false},
		{"2026-01-01", "2026-01-02 ", false},
	} {
		start, end, ok := operationPeriod(OperationSignal{From: tc.from, To: tc.to})
		if ok != tc.valid || ok && (start.Location() != time.UTC || end.Location() != time.UTC) {
			t.Errorf("日期区间 %q 至 %q 结果异常 %v %v %v", tc.from, tc.to, start, end, ok)
		}
	}
}
