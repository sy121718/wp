package seoservice

import (
	"math"
	"testing"
	"time"

	seomodel "go_wp/internal/module/seo/model"
)

func reportPairRow(query, page string, clicks, impressions, position float64) reportPair {
	return reportPair{
		Query: query, URL: page, Clicks: clicks, Impressions: impressions,
		CTR: clicks / impressions, Position: position,
		HasClicks: true, HasImpr: true, HasCTR: true, HasPos: true,
	}
}

func reportTestSource(rows ...reportPair) *reportSearchSource {
	return &reportSearchSource{
		Rows: rows,
		Collection: &seomodel.Collection{
			Status: "complete", RangeStart: time.Date(2026, 2, 12, 0, 0, 0, 0, time.UTC),
			RangeEnd:   time.Date(2026, 3, 11, 0, 0, 0, 0, time.UTC),
			ObservedAt: time.Date(2026, 3, 12, 0, 0, 0, 0, time.UTC),
		},
	}
}

func TestReportQuickWinsParity(t *testing.T) {
	source := reportTestSource(
		reportPairRow("alpha shoes", "https://example.com/a", 30, 1000, 4),
		reportPairRow("beta shoes", "https://example.com/b", 10, 1000, 3.5),
		reportPairRow("gamma shoes", "https://example.com/c", 5, 1000, 10.5),
		reportPairRow("delta shoes", "https://example.com/d", 10, 2000, 10),
	)
	output, findings := reportQuickWins(source, 20, 100)
	if output.Status != "complete" || len(output.Tables) != 1 {
		t.Fatalf("quick-wins 输出不符: %+v", output)
	}
	rows := output.Tables[0].Rows
	if len(rows) != 2 {
		t.Fatalf("quick-wins 行数 = %d，want 2", len(rows))
	}
	if got := rows[0].Cells[0].Text; got != "alpha shoes" {
		t.Fatalf("首行 = %q，want alpha shoes", got)
	}
	if got := rows[1].Cells[6].Text; got != "1.20%" {
		t.Fatalf("位置 10 目标 CTR = %q，want 1.20%%", got)
	}
	if len(findings) != 2 {
		t.Fatalf("findings = %d，want 2", len(findings))
	}
}

func TestReportCTRUnderperformersParity(t *testing.T) {
	source := reportTestSource(
		reportPairRow("eta shoes", "https://example.com/e", 20, 1000, 3.5),
		reportPairRow("theta shoes", "https://example.com/f", 5, 1000, 4),
		reportPairRow("iota shoes", "https://example.com/g", 100, 500, 2),
	)
	output, _ := reportCTRUnderperformers(source, 20, 1)
	rows := output.Tables[0].Rows
	if len(rows) != 1 {
		t.Fatalf("ctr-underperformers 行数 = %d，want 1", len(rows))
	}
	if got := rows[0].Cells[0].Text; got != "eta shoes" {
		t.Fatalf("首行 = %q，want eta shoes", got)
	}
	if got := rows[0].Cells[4].Text; got != "7.00%" {
		t.Fatalf("期望 CTR = %q，want 7.00%%", got)
	}
}

func TestReportStrikingDistanceParity(t *testing.T) {
	source := reportTestSource(
		reportPairRow("kappa guide", "https://example.com/k", 10, 1000, 10.5),
		reportPairRow("lambda guide", "https://example.com/l", 10, 1000, 10),
		reportPairRow("mu guide", "https://example.com/m", 10, 1000, 20),
		reportPairRow("nu guide", "https://example.com/n", 10, 1000, 20.5),
	)
	output, _ := reportStrikingDistance(source, 20, 0)
	rows := output.Tables[0].Rows
	if len(rows) != 2 {
		t.Fatalf("striking-distance 行数 = %d，want 2", len(rows))
	}
	if got := rows[0].Cells[0].Text; got != "kappa guide" {
		t.Fatalf("首行 = %q，want kappa guide", got)
	}
	if got := rows[1].Cells[0].Text; got != "mu guide" {
		t.Fatalf("次行 = %q，want mu guide", got)
	}
	if got := rows[1].Cells[5].Text; got != "100" {
		t.Fatalf("位置 20 分数 = %q，want 100", got)
	}
}

func TestReportSecondPageParity(t *testing.T) {
	source := reportTestSource(
		reportPairRow("xi guide", "https://example.com/a", 30, 600, 11),
		reportPairRow("omicron guide", "https://example.com/a", 10, 400, 15),
		reportPairRow("pi guide", "https://example.com/b", 20, 1000, 10),
		reportPairRow("rho guide", "https://example.com/c", 10, 1000, 20.5),
		reportPairRow("sigma guide", "https://example.com/d", 5, 100, 20),
	)
	output, _ := reportSecondPage(source, 20, 50)
	rows := output.Tables[0].Rows
	if len(rows) != 2 {
		t.Fatalf("second-page 行数 = %d，want 2", len(rows))
	}
	if got := rows[0].Cells[0].Text; got != "https://example.com/a" {
		t.Fatalf("首个页面 = %q", got)
	}
	if got := rows[0].Cells[1].Text; got != "2" {
		t.Fatalf("页面 A 查询数 = %q，want 2", got)
	}
	if got := rows[0].Cells[2].Text; got != "1000" {
		t.Fatalf("页面 A 曝光 = %q，want 1000", got)
	}
}

func TestReportCannibalisationParity(t *testing.T) {
	source := reportTestSource(
		reportPairRow("tau topic", "https://example.com/p1", 60, 600, 5),
		reportPairRow("tau topic", "https://example.com/p2", 20, 400, 8),
		reportPairRow("upsilon topic", "https://example.com/p3", 10, 100, 6),
	)
	output, findings := reportCannibalisation(source, 20, 50)
	rows := output.Tables[0].Rows
	if len(rows) != 2 {
		t.Fatalf("cannibalisation 行数 = %d，want 2", len(rows))
	}
	if got := rows[0].Cells[6].Text; got != "https://example.com/p1" {
		t.Fatalf("建议主页面 = %q，want p1", got)
	}
	if len(findings) != 1 {
		t.Fatalf("findings = %d，want 1", len(findings))
	}
	if math.Abs(findings[0].Score-400) > 1e-9 {
		t.Fatalf("重叠分数 = %v，want 400", findings[0].Score)
	}
}

func TestPartialReportPreserved(t *testing.T) {
	source := reportTestSource(reportPairRow("alpha", "https://example.com/a", 1, 1000, 5))
	source.Collection.Status = "partial"
	output, _ := reportQuickWins(source, 20, 100)
	if output.Status != "partial" {
		t.Fatalf("来源 partial 时报告状态 = %q，want partial", output.Status)
	}
	found := false
	for _, item := range output.Caveats {
		if item.Key == "rptPartial" {
			found = true
		}
	}
	if !found {
		t.Fatalf("缺少 partial 口径说明: %+v", output.Caveats)
	}
}

func TestReportMissingMetricsNotZero(t *testing.T) {
	row := reportPairRow("alpha", "https://example.com/a", 1, 1000, 5)
	row.HasCTR = false
	row.CTR = 0
	source := reportTestSource(row)
	output, findings := reportQuickWins(source, 20, 100)
	if len(output.Tables) != 0 && len(output.Tables[0].Rows) != 0 {
		t.Fatalf("缺 CTR 的行不得按 0 进入报告: %+v", output.Tables)
	}
	if len(findings) != 0 {
		t.Fatalf("缺指标行不得产生发现: %+v", findings)
	}
}
