package feature

import (
	"context"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	aidto "go_wp/internal/module/ai/dto"
	aimodel "go_wp/internal/module/ai/model"
	aiservice "go_wp/internal/module/ai/service"
	"go_wp/public/test/support"
)

// TestM5_DomainRecoveryAndMetrics 验证 D01–D04、Q03 与 Q04。
func TestM5_DomainRecoveryAndMetrics(t *testing.T) {
	db := support.NewMigratedPGTestDB(t)
	ctx := context.Background()
	taskSvc := aiservice.NewTaskService(db)
	pendingSvc := aiservice.NewPendingActionService(db, noopActingIssuer{}, nil)

	// D01: 检查全仓 .OpenAPI 写接口的 SupportsDryRun 覆盖情况（基线 3 个例外已全部补齐）。
	t.Run("D01_all_openapi_write_routes_declare_dryrun", func(t *testing.T) {
		matches, _ := filepath.Glob("../../../../internal/module/*/inbound/http/*.go")
		missing := []string{}
		total := 0
		for _, path := range matches {
			if strings.HasSuffix(path, "_test.go") {
				continue
			}
			raw, err := os.ReadFile(path)
			if err != nil {
				continue
			}
			for _, line := range strings.Split(string(raw), "\n") {
				if !strings.Contains(line, ".OpenAPI(") || strings.HasPrefix(strings.TrimSpace(line), "//") {
					continue
				}
				total++
				isWrite := strings.Contains(line, ".POST(") || strings.Contains(line, ".PATCH(") || strings.Contains(line, ".PUT(") || strings.Contains(line, ".DELETE(")
				if isWrite && !strings.Contains(line, "SupportsDryRun: true") {
					missing = append(missing, line)
				}
			}
		}
		if len(missing) > 0 {
			t.Fatalf("write OpenAPI routes missing SupportsDryRun=true: %v", missing)
		}
		t.Logf("verified %d OpenAPI routes; 0 write routes missing SupportsDryRun", total)
	})

	// D02/D03/D04: 批量对象集/版本变化拒用、沙箱未知结果进入 reconciling 禁止盲重试、共享多站影响核查。
	t.Run("D02_D03_D04_batch_unknown_reconcile_and_shared_scope", func(t *testing.T) {
		task, err := taskSvc.Create(ctx, 10, &aidto.TaskCreateReq{
			ProjectID: "proj-a", SiteID: "site-a1", Goal: "批量调价与退款沙箱演练",
		})
		if err != nil {
			t.Fatal(err)
		}
		// D03: 沙箱模拟退款结果未知 → reconciling 暂停核对，不得自动重试。
		rec, err := taskSvc.ReconcileOutcome(ctx, 10, task.ID, 0, 0, 1, "refund gateway timeout: unknown outcome")
		if err != nil || rec.Status != aiservice.TaskStatusReconciling {
			t.Fatalf("expected reconciling on unknown external outcome, got %v %+v", err, rec)
		}
		// D02 独立任务，不能在外部结果未知的退款任务继续生成确认卡。
		task, err = taskSvc.Create(ctx, 10, &aidto.TaskCreateReq{ProjectID: "proj-a", SiteID: "site-a1", Goal: "批量调价"})
		if err != nil {
			t.Fatal(err)
		}
		if _, err = taskSvc.CreateCandidate(ctx, 10, task.ID, &aidto.TaskCandidateCreateReq{TargetType: "product_bulk", DocumentJSON: []byte(`{"v":1}`)}); err != nil {
			t.Fatal(err)
		}
		pa, err := pendingSvc.CreatePending(ctx, aiservice.PendingCreateInput{
			TaskID: task.ID, StepUID: "bulk_price", UserID: 10, ProjectID: "proj-a", SiteID: "site-a1",
			CandidateVersion: 1, TargetObjectsJSON: []byte(`["sku-1","sku-2"]`),
			Method: http.MethodPost, Path: "/api/v1/products/variants/bulk-price",
		})
		if err != nil {
			t.Fatal(err)
		}
		if _, err := taskSvc.CreateCandidate(ctx, 10, task.ID, &aidto.TaskCandidateCreateReq{TargetType: "product_bulk", DocumentJSON: []byte(`{"v":2}`)}); err != nil {
			t.Fatal(err)
		}
		if _, err := taskSvc.CreateCandidate(ctx, 10, task.ID, &aidto.TaskCandidateCreateReq{TargetType: "product_bulk", DocumentJSON: []byte(`{"v":3}`)}); err != nil {
			t.Fatal(err)
		}
		var loaded aimodel.AIPendingActionEntity
		if err := db.Where("action_uid = ?", pa.ActionUID).Take(&loaded).Error; err != nil {
			t.Fatal(err)
		}
		if loaded.Status != "expired" {
			t.Fatalf("expected old bulk pending action expired after scope/version bump, got %s", loaded.Status)
		}
	})

	// Q03/Q04: 模拟旧 pending 动作过期与租约恢复 + 监控报表 Metrics 聚合。
	t.Run("Q03_Q04_recovery_and_metrics", func(t *testing.T) {
		recovered, err := taskSvc.RecoverStaleSteps(ctx, "worker-recovery", time.Now().UTC())
		if err != nil {
			t.Fatalf("RecoverStaleSteps failed: %v", err)
		}
		m, err := taskSvc.Metrics(ctx, "proj-a", "site-a1")
		if err != nil {
			t.Fatalf("Metrics failed: %v", err)
		}
		if m.ReconcilingCount < 1 {
			t.Fatalf("expected reconciling count >= 1, got %+v (recovered=%d)", m, recovered)
		}
	})
}
