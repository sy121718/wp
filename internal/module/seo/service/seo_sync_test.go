package seoservice

import (
	"testing"
	"time"

	json "go_wp/pkg/jsonx"
)

// TestGSCDailyKeepsMissingAsMissing 钉住「上游没返回到指标不能写成 0」。
func TestGSCDailyKeepsMissingAsMissing(t *testing.T) {
	var resp gscAPIResponse
	if err := json.Unmarshal([]byte(`{"rows":[{"keys":["2026-11-20"],"clicks":5,"impressions":100}]}`), &resp); err != nil {
		t.Fatal(err)
	}
	metrics, rows := gscDaily(resp)
	if len(rows) != 1 {
		t.Fatalf("行数 = %d，want 1", len(rows))
	}
	if rows[0].CTR != nil || rows[0].Position != nil {
		t.Fatalf("上游缺失的指标应保持 nil: %+v", rows[0])
	}
	if len(metrics) != 2 {
		t.Fatalf("只应写入 clicks/impressions 两条指标，实际 %d", len(metrics))
	}
	for _, metric := range metrics {
		if metric.Metric == "ctr" || metric.Metric == "position" {
			t.Fatalf("缺失指标不应补 0: %+v", metric)
		}
	}
}

// TestGSCDetailRowsCarriesDimensionKey 钉住查询/页面批次把 key 放进对应列。
func TestGSCDetailRowsCarriesDimensionKey(t *testing.T) {
	var resp gscAPIResponse
	if err := json.Unmarshal([]byte(`{"rows":[{"keys":["vape"],"clicks":1,"impressions":2,"position":3}]}`), &resp); err != nil {
		t.Fatal(err)
	}
	rows := gscDetailRows(resp, "query")
	if len(rows) != 1 || rows[0].Query == nil || *rows[0].Query != "vape" || rows[0].Page != nil {
		t.Fatalf("query 批次列映射错误: %+v", rows)
	}
}

// TestGA4DailySkipsBlankMetrics 钉住 GA4 空指标值不写 0。
func TestGA4DailySkipsBlankMetrics(t *testing.T) {
	var resp ga4APIResponse
	if err := json.Unmarshal([]byte(`{"rows":[{"dimensionValues":[{"value":"2026-11-20"}],"metricValues":[{"value":"12"},{"value":""},{"value":"30"}]}]}`), &resp); err != nil {
		t.Fatal(err)
	}
	metrics, rows := ga4Daily(resp, "123")
	if len(rows) != 1 {
		t.Fatalf("行数 = %d，want 1", len(rows))
	}
	if len(metrics) != 2 {
		t.Fatalf("空指标不应写入，实际 %d 条", len(metrics))
	}
	for _, metric := range metrics {
		if metric.Metric == "totalUsers" {
			t.Fatalf("空 totalUsers 不应补 0: %+v", metric)
		}
	}
}

// TestGoogleReportRangeEndsYesterday 钉住报表窗口到昨天，且天数可夹取。
func TestGoogleReportRangeEndsYesterday(t *testing.T) {
	now := time.Date(2026, 11, 23, 12, 0, 0, 0, time.UTC)
	s := &Service{now: func() time.Time { return now }}
	start, end := s.googleReportRange(7)
	if end.Format("2006-01-02") != "2026-11-22" {
		t.Fatalf("end = %s，want 2026-11-22", end)
	}
	if start.Format("2006-01-02") != "2026-11-16" {
		t.Fatalf("start = %s，want 2026-11-16", start)
	}
}
