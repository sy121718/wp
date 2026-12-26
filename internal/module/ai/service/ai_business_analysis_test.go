package aiservice

import (
	"context"
	"math"
	"testing"

	aienums "go_wp/internal/module/ai/enums"
)

func TestBusinessAnalysisChangeBoundaries(t *testing.T) {
	report := businessReport{
		Current:  businessPeriod{Sales: &saleMetrics{Orders: 4, Paid: 1, Net: math.MaxInt64}, Traffic: &trafficMetrics{Views: 3, Visitors: 2}, Metric: "unique"},
		Previous: businessPeriod{Sales: &saleMetrics{Orders: 3, Paid: 0, Net: -1}, Traffic: &trafficMetrics{Views: 6, Visitors: 3}, Metric: "visitor_days"},
	}
	report.comparePeriods()
	if delta := report.Changes["orders"]; delta.Difference != 1 || delta.Percent == nil || *delta.Percent != 33.33 {
		t.Fatalf("订单比较 %v", delta)
	}
	if delta := report.Changes["views"]; delta.Difference != -3 || delta.Percent == nil || *delta.Percent != -50 {
		t.Fatalf("流量比较 %v", delta)
	}
	if delta := report.Changes["paidOrders"]; delta.Difference != 1 || delta.Percent != nil {
		t.Fatalf("零基数 %v", delta)
	}
	if _, ok := report.Changes["visitors"]; ok {
		t.Fatal("混用访客人日和去重访客")
	}
	if _, ok := report.Changes["netSalesCents"]; ok {
		t.Fatal("差额溢出")
	}
}

func TestBusinessAnalysisRejectsOverride(t *testing.T) {
	provider := new(OpenAPIToolProvider)
	ctx := WithOverview(context.Background(), 23, "p", "s")
	for _, input := range []string{`{"days":0}`, `{"days":32}`, `{"projectId":"other"}`, `{"siteId":"x"}`, `{"endDate":"2999-01-01"}`} {
		res, err := provider.businessAnalysis(ctx, 23, input)
		if err != nil || res.Status != aienums.ToolCallStatusArgsError {
			t.Fatalf("范围或日期越界 %s %v %v", input, res, err)
		}
	}
}
