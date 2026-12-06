package feature

import (
	"context"
	"errors"
	"testing"
	"time"

	"gorm.io/gorm"

	seodto "go_wp/internal/module/seo/dto"
	seoenums "go_wp/internal/module/seo/enums"
	seomodel "go_wp/internal/module/seo/model"
	seoservice "go_wp/internal/module/seo/service"
	skillcontract "go_wp/internal/module/skill/contract"
	"go_wp/public/test/support"
)

type fakeJobSkill struct{}

func (fakeJobSkill) RunForJob(context.Context, skillcontract.RunRequest) (*skillcontract.RunResult, error) {
	return &skillcontract.RunResult{
		RunID: "run-1", Status: "completed",
		Result: []byte(`{"hits":[{"title":"退款政策","snippet":"签收后七天"}]}`),
	}, nil
}

func newJobFixture(t *testing.T) (*seoservice.Service, *gorm.DB, string, string) {
	t.Helper()
	db := support.NewMigratedPGTestDB(t)
	projectID := "99999999-9999-9999-9999-999999999999"
	seedSEOProject(t, db, projectID, "任务工作流站")
	svc := seoservice.NewService(db, "test-secret", nil)
	jobID, err := svc.CreateJob(context.Background(), &seodto.JobCreateReq{
		Project: projectID, Goal: "检查退款政策引用",
	}, 7)
	if err != nil {
		t.Fatalf("创建任务失败: %v", err)
	}
	return svc, db, projectID, jobID
}

// TestPauseStopsClaims 验证暂停后租约领取被拦截，恢复后可以继续领取。
func TestPauseStopsClaims(t *testing.T) {
	svc, db, projectID, jobID := newJobFixture(t)
	ctx := context.Background()
	if err := svc.ControlJob(ctx, &seodto.JobControlReq{
		Project: projectID, JobID: jobID, Action: "pause",
	}); err != nil {
		t.Fatalf("暂停失败: %v", err)
	}
	model := seomodel.New(db)
	if _, err := model.ClaimNode(ctx, projectID, jobID, "worker-a"); !errors.Is(err, seoenums.Err(seoenums.ErrJobNoClaim)) {
		t.Fatalf("暂停任务不应被领取，实际 %v", err)
	}
	job, err := model.JobByID(ctx, projectID, jobID)
	if err != nil || job == nil {
		t.Fatalf("读取任务失败: %+v %v", job, err)
	}
	if _, err := model.TransitionJob(ctx, projectID, jobID, job.Version, []string{"paused"}, "ready", ""); err != nil {
		t.Fatalf("恢复任务失败: %v", err)
	}
	claimed, err := model.ClaimNode(ctx, projectID, jobID, "worker-a")
	if err != nil {
		t.Fatalf("恢复后领取失败: %v", err)
	}
	if claimed.NodeKey != "coordinator" || claimed.State != "running" {
		t.Fatalf("领取节点不符: %+v", claimed)
	}
}

// TestJobWorkflowCompletesWithSkill 验证只读角色链完成、证据与复核结论落库。
func TestJobWorkflowCompletesWithSkill(t *testing.T) {
	svc, _, projectID, jobID := newJobFixture(t)
	svc.Link(seoservice.SeoLinkDeps{SkillRunner: fakeJobSkill{}})
	if err := svc.ControlJob(context.Background(), &seodto.JobControlReq{
		Project: projectID, JobID: jobID, Action: "start",
	}); err != nil {
		t.Fatalf("启动失败: %v", err)
	}
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		detail, err := svc.JobDetailPage(context.Background(), projectID, jobID)
		if err != nil {
			t.Fatalf("读取任务失败: %v", err)
		}
		if detail.Job.State == "succeeded" {
			if len(detail.ToolCalls) != 1 || detail.ToolCalls[0].Status != "succeeded" {
				t.Fatalf("工具调用证据不符: %+v", detail.ToolCalls)
			}
			if len(detail.Verdicts) != 1 || detail.Verdicts[0].Decision != "pass" {
				t.Fatalf("复核结论不符: %+v", detail.Verdicts)
			}
			return
		}
		if detail.Job.State == "failed" {
			t.Fatalf("任务失败: %+v", detail.Job)
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatal("任务未在超时内完成")
}

// TestActiveJobQuota 验证未结束任务达到上限后拒绝继续创建。
func TestActiveJobQuota(t *testing.T) {
	svc, _, projectID, _ := newJobFixture(t)
	ctx := context.Background()
	for i := 0; i < 19; i++ {
		if _, err := svc.CreateJob(ctx, &seodto.JobCreateReq{
			Project: projectID, Goal: "配额测试",
		}, 7); err != nil {
			t.Fatalf("第 %d 个任务创建失败: %v", i+2, err)
		}
	}
	if _, err := svc.CreateJob(ctx, &seodto.JobCreateReq{
		Project: projectID, Goal: "超出配额",
	}, 7); !errors.Is(err, seoenums.Err(seoenums.ErrJobQuota)) {
		t.Fatalf("达到上限后应拒绝创建，实际 %v", err)
	}
}

// TestApprovalParamHash 验证审批绑定操作、对象、参数哈希与有效期。
func TestApprovalParamHash(t *testing.T) {
	svc, db, projectID, _ := newJobFixture(t)
	ctx := context.Background()
	params := `{"target":"example.com","url":"https://example.com/a"}`
	approvalID, err := svc.CreateWriteApproval(ctx, projectID, "submit.indexnow", "example.com", params, time.Hour)
	if err != nil {
		t.Fatalf("创建审批失败: %v", err)
	}
	if err := svc.DecideJobApproval(ctx, &seodto.JobApprovalDecisionReq{
		Project: projectID, ApprovalID: approvalID, Decision: "approved",
	}, 7); err != nil {
		t.Fatalf("批准失败: %v", err)
	}
	if err := svc.CheckWriteApproval(ctx, projectID, "submit.indexnow", "example.com", params, approvalID); err != nil {
		t.Fatalf("匹配审批被拒绝: %v", err)
	}
	if err := svc.CheckWriteApproval(ctx, projectID, "submit.indexnow", "example.com",
		`{"target":"example.com","url":"https://example.com/b"}`, approvalID); !errors.Is(err, seoenums.Err(seoenums.ErrApprovalMismatch)) {
		t.Fatalf("参数变化应为不匹配，实际 %v", err)
	}
	if err := svc.CheckWriteApproval(ctx, projectID, "submit.indexnow", "example.com", params, ""); !errors.Is(err, seoenums.Err(seoenums.ErrApprovalRequired)) {
		t.Fatalf("缺审批应为 required，实际 %v", err)
	}
	if err := db.Exec(`UPDATE seo_approvals SET expires_at = now() - interval '1 minute' WHERE id = ?`, approvalID).Error; err != nil {
		t.Fatalf("设置过期失败: %v", err)
	}
	if err := svc.CheckWriteApproval(ctx, projectID, "submit.indexnow", "example.com", params, approvalID); !errors.Is(err, seoenums.Err(seoenums.ErrApprovalExpired)) {
		t.Fatalf("过期审批应为 expired，实际 %v", err)
	}
}

// TestUnknownOutcomeRequiresReconcile 验证结果未知时只核对、不盲重试。
func TestUnknownOutcomeRequiresReconcile(t *testing.T) {
	svc, db, projectID, jobID := newJobFixture(t)
	ctx := context.Background()
	detail, err := svc.JobDetailPage(ctx, projectID, jobID)
	if err != nil || len(detail.Nodes) == 0 {
		t.Fatalf("读取节点失败: %+v %v", detail, err)
	}
	callID, err := svc.StartToolCall(ctx, projectID, jobID, detail.Nodes[0].ID,
		"submit.indexnow", "example.com", `{"url":"https://example.com/a"}`)
	if err != nil {
		t.Fatalf("开始工具调用失败: %v", err)
	}
	if err := svc.FinishToolCall(ctx, projectID, callID, "unknown", `{"remoteId":"r1"}`, ""); err != nil {
		t.Fatalf("写入未知结果失败: %v", err)
	}
	outcome, err := svc.ReconcileToolCall(ctx, projectID, callID)
	if err != nil || outcome.Status != "requires_readback" {
		t.Fatalf("未知结果应要求核对: %+v %v", outcome, err)
	}
	if err := svc.RetryToolCall(ctx, projectID, callID); !errors.Is(err, seoenums.Err(seoenums.ErrUnknownOutcome)) {
		t.Fatalf("未知结果不应重试，实际 %v", err)
	}
	if err := db.Exec(`UPDATE seo_tool_calls SET status = 'succeeded', readback = '{"ok":true}'::jsonb WHERE id = ?`, callID).Error; err != nil {
		t.Fatalf("设置读回失败: %v", err)
	}
	outcome, err = svc.ReconcileToolCall(ctx, projectID, callID)
	if err != nil || outcome.Status != "succeeded" {
		t.Fatalf("读回后状态不符: %+v %v", outcome, err)
	}
	if err := svc.RetryToolCall(ctx, projectID, callID); err != nil {
		t.Fatalf("已确认成功的调用应允许幂等处理: %v", err)
	}
}

// TestWriterCannotAudit 验证 writer 不能给自己的任务出复核结论。
func TestWriterCannotAudit(t *testing.T) {
	svc, _, projectID, jobID := newJobFixture(t)
	ctx := context.Background()
	if err := svc.RecordVerdict(ctx, projectID, jobID, 7, 7, "pass", ""); !errors.Is(err, seoenums.Err(seoenums.ErrWriterCannotAudit)) {
		t.Fatalf("writer 自审应被拒绝，实际 %v", err)
	}
	if err := svc.RecordVerdict(ctx, projectID, jobID, 7, 0, "revise", ""); !errors.Is(err, seoenums.Err(seoenums.ErrJobInvalid)) {
		t.Fatalf("返工缺少说明应被拒绝，实际 %v", err)
	}
	if err := svc.RecordVerdict(ctx, projectID, jobID, 7, 0, "pass", ""); err != nil {
		t.Fatalf("独立复核失败: %v", err)
	}
	detail, err := svc.JobDetailPage(ctx, projectID, jobID)
	if err != nil || len(detail.Verdicts) != 1 || detail.Verdicts[0].Reviewer != 0 {
		t.Fatalf("复核结论未落库: %+v %v", detail, err)
	}
}

// TestBudgetReservation 验证 numeric 预留、余额上限与结算。
func TestBudgetReservation(t *testing.T) {
	svc, db, projectID, _ := newJobFixture(t)
	ctx := context.Background()
	if err := svc.SaveBudget(ctx, &seodto.JobBudgetReq{
		Project: projectID, Currency: "usd", Limit: "100",
	}); err != nil {
		t.Fatalf("保存预算失败: %v", err)
	}
	page, err := svc.TasksPage(ctx, projectID)
	if err != nil || len(page.Budgets) != 1 || page.Budgets[0].Limit != "100" {
		t.Fatalf("任务页预算不符: %+v %v", page, err)
	}
	reservationID, err := svc.ReserveBudget(ctx, projectID, "USD", "60")
	if err != nil {
		t.Fatalf("预留 60 失败: %v", err)
	}
	if _, err := svc.ReserveBudget(ctx, projectID, "USD", "50"); !errors.Is(err, seoenums.Err(seoenums.ErrBudgetExceeded)) {
		t.Fatalf("超额预留应被拒绝，实际 %v", err)
	}
	if err := svc.SettleBudget(ctx, projectID, reservationID, "55"); err != nil {
		t.Fatalf("结算失败: %v", err)
	}
	var reserved, spent string
	if err := db.Raw(`SELECT reserved_amount::text, spent_amount::text FROM seo_budgets
		WHERE project_id = ? AND currency = 'USD'`, projectID).Row().Scan(&reserved, &spent); err != nil {
		t.Fatalf("读取预算失败: %v", err)
	}
	if reserved != "0.000000" || spent != "55.000000" {
		t.Fatalf("结算后预算 = %s / %s，期望 0 / 55", reserved, spent)
	}
	if err := svc.SettleBudget(ctx, projectID, reservationID, "0"); !errors.Is(err, seoenums.Err(seoenums.ErrReservationGone)) {
		t.Fatalf("重复结算应失败，实际 %v", err)
	}
	if _, err := svc.ReserveBudget(ctx, projectID, "USD", "50"); !errors.Is(err, seoenums.Err(seoenums.ErrBudgetExceeded)) {
		t.Fatalf("结算后余额应为 45，实际 %v", err)
	}
	if _, err := svc.ReserveBudget(ctx, projectID, "EUR", "1"); !errors.Is(err, seoenums.Err(seoenums.ErrBudgetMissing)) {
		t.Fatalf("缺少币种预算应失败，实际 %v", err)
	}
}
