package feature

import (
	"context"
	"testing"
	"time"

	seodto "go_wp/internal/module/seo/dto"
	seoservice "go_wp/internal/module/seo/service"
	"go_wp/public/test/support"
)

func waitReportRun(t *testing.T, svc *seoservice.Service, projectID string, runID int64) *seodto.ReportRunDetailResp {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		detail, err := svc.ReportRunDetail(context.Background(), projectID, runID)
		if err != nil {
			t.Fatalf("读取报告批次失败: %v", err)
		}
		if !detail.Running {
			return detail
		}
		time.Sleep(25 * time.Millisecond)
	}
	t.Fatalf("报告批次 %d 未在超时内完成", runID)
	return nil
}

// TestReportIndexCoverageMissingSnapshot 钉住：没有 Page Indexing 快照时
// 不推断收录数，结果保留 partial 与明确口径。
func TestReportIndexCoverageMissingSnapshot(t *testing.T) {
	db := support.NewMigratedPGTestDB(t)
	projectID := "55555555-5555-5555-5555-555555555555"
	seedSEOProject(t, db, projectID, "报告测试站")
	svc := seoservice.NewService(db, "test-secret", nil)

	runID, err := svc.StartReport(context.Background(), &seodto.ReportRunReq{
		Project: projectID, Report: "index-coverage", Limit: 20,
	})
	if err != nil {
		t.Fatalf("发起索引覆盖报告失败: %v", err)
	}
	detail := waitReportRun(t, svc, projectID, runID)
	if !detail.HasResult || detail.Output.Status != "partial" {
		t.Fatalf("缺少快照应返回 partial 结果: %+v", detail)
	}
	for _, metric := range detail.Output.Summary {
		if metric.LabelKey == "rptSumIndexed" || metric.LabelKey == "rptSumExcluded" {
			t.Fatalf("缺少快照时不得写出收录数字: %+v", metric)
		}
	}
	found := false
	for _, item := range detail.Output.Caveats {
		if item.Key == "rptNoSnapshot" {
			found = true
		}
	}
	if !found {
		t.Fatalf("缺少无快照口径: %+v", detail.Output.Caveats)
	}
}

// TestReportWithoutQueryPageCollection 钉住：机会报告缺源时显式为空，
// 不把 0 行当作“没有机会”的全站结论。
func TestReportWithoutQueryPageCollection(t *testing.T) {
	db := support.NewMigratedPGTestDB(t)
	projectID := "66666666-6666-6666-6666-666666666666"
	seedSEOProject(t, db, projectID, "报告空源站")
	svc := seoservice.NewService(db, "test-secret", nil)

	runID, err := svc.StartReport(context.Background(), &seodto.ReportRunReq{
		Project: projectID, Report: "quick-wins", Limit: 20, MinImpressions: 100,
	})
	if err != nil {
		t.Fatalf("发起 quick-wins 失败: %v", err)
	}
	detail := waitReportRun(t, svc, projectID, runID)
	if detail.Status != "partial" || detail.Output.Status != "empty" {
		t.Fatalf("缺 query+page 源时状态不符: %+v", detail)
	}
	found := false
	for _, item := range detail.Output.Caveats {
		if item.Key == "rptNoGSC" {
			found = true
		}
	}
	if !found {
		t.Fatalf("缺少无 GSC 口径: %+v", detail.Output.Caveats)
	}
}
