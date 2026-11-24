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

// TestReportFindingsToTasksAndApprovals 走完整闭环：
// 报告 finding → 幂等建任务 → 待审核 → 通过/打回 → 完成。
func TestReportFindingsToTasksAndApprovals(t *testing.T) {
	db := support.NewMigratedPGTestDB(t)
	ctx := context.Background()
	projectID := "77777777-7777-7777-7777-777777777777"
	seedSEOProject(t, db, projectID, "任务闭环站")
	if err := db.Exec(`INSERT INTO seo_collections
		(project_id, provider, kind, source, status, range_start, range_end, dimensions, observed_at, row_count)
		VALUES (?, 'gsc', 'query_page', 'manual', 'complete', '2026-11-01', '2026-11-28', '["query","page"]'::jsonb, now(), 2)`, projectID).Error; err != nil {
		t.Fatalf("造采集批次失败: %v", err)
	}
	if err := db.Exec(`INSERT INTO seo_gsc_rows
		(project_id, collection_id, row_index, search_type, data_state, query, page, clicks, impressions, ctr, position, dimensions, keys)
		SELECT ?, id, v.idx, 'web', 'final', v.q, v.p, v.clicks, v.impr, v.clicks/v.impr, v.pos,
		       '["query","page"]'::jsonb, jsonb_build_array(v.q, v.p)
		FROM seo_collections, (VALUES
			(0, 'vape shoes', 'https://example.com/a', 10, 1000, 5),
			(1, 'vape guide', 'https://example.com/b', 5, 1000, 8)
		) AS v(idx, q, p, clicks, impr, pos)
		WHERE project_id = ? AND kind = 'query_page'`, projectID, projectID).Error; err != nil {
		t.Fatalf("造 query+page 行失败: %v", err)
	}
	svc := seoservice.NewService(db, "test-secret", nil)
	runID, err := svc.StartReport(ctx, &seodto.ReportRunReq{
		Project: projectID, Report: "quick-wins", Limit: 20, MinImpressions: 100,
	})
	if err != nil {
		t.Fatalf("运行报告失败: %v", err)
	}
	detail := waitReportRun(t, svc, projectID, runID)
	if detail.FindingCount == 0 {
		t.Fatalf("报告应有可转任务的 finding: %+v", detail)
	}
	created, err := svc.CreateTasksFromReport(ctx, &seodto.ReportTaskCreateReq{Project: projectID, RunID: runID}, 7)
	if err != nil || created != 2 {
		t.Fatalf("建任务 = %d, err=%v，want 2", created, err)
	}
	created, err = svc.CreateTasksFromReport(ctx, &seodto.ReportTaskCreateReq{Project: projectID, RunID: runID}, 7)
	if err != nil || created != 0 {
		t.Fatalf("重复建任务应幂等，created=%d err=%v", created, err)
	}
	review, err := svc.ReviewPage(ctx, projectID)
	if err != nil || len(review.Tasks) != 2 {
		t.Fatalf("待审核任务不符: %+v %v", review, err)
	}
	firstID := review.Tasks[0].ID
	secondID := review.Tasks[1].ID
	if err := svc.DecideTask(ctx, &seodto.TaskVerdictReq{
		Project: projectID, TaskID: firstID, Decision: "approved",
	}, 7); err != nil {
		t.Fatalf("通过任务失败: %v", err)
	}
	if err := svc.DecideTask(ctx, &seodto.TaskVerdictReq{
		Project: projectID, TaskID: secondID, Decision: "rejected", Note: "证据不足",
	}, 7); err != nil {
		t.Fatalf("打回任务失败: %v", err)
	}
	page, err := svc.TasksPage(ctx, projectID)
	if err != nil || page.Pending != 0 {
		t.Fatalf("审批后不应再有待审核: %+v %v", page, err)
	}
	if err := svc.CompleteTask(ctx, projectID, firstID); err != nil {
		t.Fatalf("完成任务失败: %v", err)
	}
	page, err = svc.TasksPage(ctx, projectID)
	if err != nil {
		t.Fatalf("读取任务失败: %v", err)
	}
	statuses := map[int64]string{}
	for _, task := range page.Tasks {
		statuses[task.ID] = task.Status
	}
	if statuses[firstID] != "done" || statuses[secondID] != "rejected" {
		t.Fatalf("任务终态不符: %+v", statuses)
	}
}
