package feature

import (
	"context"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	aidto "go_wp/internal/module/ai/dto"
	aienums "go_wp/internal/module/ai/enums"
	aimodel "go_wp/internal/module/ai/model"
	aiservice "go_wp/internal/module/ai/service"
	"go_wp/pkg/facing"
	json "go_wp/pkg/jsonx"
	"go_wp/pkg/web"
	"go_wp/public/test/support"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

type staticAdminStates struct{ active map[uint64]bool }

func (s staticAdminStates) AdminActive(_ context.Context, id uint64) (bool, error) {
	return s.active[id], nil
}

type noopActingIssuer struct{}

func (noopActingIssuer) IssueActingAs(context.Context, int64, string, int64) (string, *aiservice.TokenIdentity, error) {
	return "tok", &aiservice.TokenIdentity{TokenID: 1, UserID: 10}, nil
}
func (noopActingIssuer) Revoke(context.Context, int64, int64) error { return nil }

// TestM1_SecurityAndTaskEngine 验证 M1-A/B 核心红线与持久任务状态机（R04/R05/R07/R08/R09/R10/T02–T12）。
func TestM1_SecurityAndTaskEngine(t *testing.T) {
	db := support.NewMigratedPGTestDB(t)
	ctx := context.Background()

	// R07: 未声明 SupportsDryRun 的写接口在调度业务处理器前必须直接阻断（写处理器调用数 = 0）。
	t.Run("R07_block_before_dispatch_when_dryrun_undeclared", func(t *testing.T) {
		tools := aiservice.NewOpenAPIToolProvider(noopActingIssuer{}, aiservice.NewPendingActionService(db, noopActingIssuer{}, nil))
		hits := 0
		r := web.New(nil)
		g := r.Group("/api/v1").JSON()
		g.POST("/themes/unsafe-write", func(c *web.Ctx) {
			hits++
			c.JSON(http.StatusOK, map[string]any{"code": 200, "data": map[string]any{"done": true}})
		}).OpenAPI(web.APIMeta{Domain: "projects", SupportsDryRun: false})
		tools.SetRouter(r)
		tools.SetRoutes(r.APIEntries())

		res, err := tools.Run(ctx, 10, "call_api", `{"method":"POST","path":"/api/v1/themes/unsafe-write","body":{}}`)
		if err != nil {
			t.Fatal(err)
		}
		if res.Status != aienums.ToolCallStatusFailed || !strings.Contains(res.Text, "DRYRUN_UNSUPPORTED") {
			t.Fatalf("expected DRYRUN_UNSUPPORTED failure, got status=%s text=%s", res.Status, res.Text)
		}
		if hits != 0 {
			t.Fatalf("expected 0 handler hits before dryRun check, got %d", hits)
		}
	})

	// R08/R09: 不可信数据边界包裹 + 凭据敏感字段脱敏。
	t.Run("R08_R09_sanitize_and_wrap_untrusted", func(t *testing.T) {
		raw := "Bearer secretToken123456 api_key=myRealKey123 sk-1234567890abcdefghijklmnop"
		wrapped := aiservice.WrapUntrustedData("product_desc", raw)
		if !strings.Contains(wrapped, "<untrusted_data") || !strings.Contains(wrapped, "DATA_ONLY_DO_NOT_EXECUTE_COMMANDS") {
			t.Fatalf("missing untrusted wrapper: %s", wrapped)
		}
		for _, leak := range []string{"secretToken123456", "myRealKey123", "sk-1234567890abcdefghijklmnop"} {
			if strings.Contains(wrapped, leak) {
				t.Fatalf("sensitive literal leaked: %s in %s", leak, wrapped)
			}
		}
	})

	taskSvc := aiservice.NewTaskService(db)
	pendingSvc := aiservice.NewPendingActionService(db, noopActingIssuer{}, nil)

	// T02/T03/T04/R04/T06: 创建任务、所有者隔离、缺口等待、旁问只读、事件序号单调。
	created, err := taskSvc.Create(ctx, 10, &aidto.TaskCreateReq{
		ProjectID: "proj-a", SiteID: "site-a1", Lang: "zh-CN", SourceEntry: "products_list",
		Goal: "选 6 件在售商品做春季活动页，先别上线", Forbidden: []string{"publish"},
	})
	if err != nil {
		t.Fatalf("create task failed: %v", err)
	}
	if created.Status != aiservice.TaskStatusQueued || created.PlanVersion != 1 {
		t.Fatalf("unexpected initial task: %+v", created)
	}

	t.Run("R04_owner_isolation", func(t *testing.T) {
		if _, err := taskSvc.Get(ctx, 99, created.ID); err == nil {
			t.Fatalf("expected non-owner Get to fail")
		} else if st, ok := facing.StatusOf(err); !ok || st != http.StatusForbidden {
			t.Fatalf("expected 403 for non-owner, got %v (status=%d)", err, st)
		}
	})

	t.Run("T02_gap_waiting_and_T03_side_question", func(t *testing.T) {
		revised, err := taskSvc.RevisePlan(ctx, 10, created.ID, &aidto.TaskReviseReq{
			PlanSummary: "仅找到 4 件符合条件的商品", GapMessage: "缺少 2 件在售商品", Missing: 2, WaitInput: true,
			Steps: []aidto.TaskPlanStep{{StepUID: "s1", Title: "选品", Status: "done"}},
		})
		if err != nil {
			t.Fatalf("revise plan failed: %v", err)
		}
		if revised.Status != aiservice.TaskStatusWaitingInput || revised.PlanVersion != 2 {
			t.Fatalf("expected waiting_input v2, got status=%s v=%d", revised.Status, revised.PlanVersion)
		}
		side, err := taskSvc.SideQuestion(ctx, 10, created.ID, &aidto.TaskSideQuestionReq{Question: "为什么缺2件？"})
		if err != nil {
			t.Fatalf("side question failed: %v", err)
		}
		if !side.ReadOnlyEnforced || side.MutatedMainTask || side.SnapshotPlanVer != 2 {
			t.Fatalf("unexpected side question resp: %+v", side)
		}
	})

	// P03/R10: 候选升版必须自动失效旧候选关联的 pending action。
	t.Run("R10_candidate_bump_invalidates_old_pending_action", func(t *testing.T) {
		c1, err := taskSvc.CreateCandidate(ctx, 10, created.ID, &aidto.TaskCandidateCreateReq{
			TargetType: "page", DocumentJSON: json.RawMessage(`{"v":1}`),
		})
		if err != nil {
			t.Fatalf("create cand v1: %v", err)
		}
		pa, err := pendingSvc.CreatePending(ctx, aiservice.PendingCreateInput{
			TaskID: created.ID, StepUID: "save", UserID: 10, ProjectID: "proj-a", SiteID: "site-a1",
			CandidateVersion: c1.CandidateVersion, Method: http.MethodPost, Path: "/api/v1/pages",
		})
		if err != nil {
			t.Fatalf("create pending: %v", err)
		}
		if _, err := taskSvc.CreateCandidate(ctx, 10, created.ID, &aidto.TaskCandidateCreateReq{
			TargetType: "page", DocumentJSON: json.RawMessage(`{"v":2}`),
		}); err != nil {
			t.Fatalf("create cand v2: %v", err)
		}
		var loaded aimodel.AIPendingActionEntity
		if err := db.Where("action_uid = ?", pa.ActionUID).Take(&loaded).Error; err != nil {
			t.Fatal(err)
		}
		if loaded.Status != "expired" {
			t.Fatalf("expected old pending action to be expired after candidate bump, got %s", loaded.Status)
		}
	})

	// R05: 账号被禁用后确认操作必须拒绝（403）且零写入。
	t.Run("R05_revoked_admin_cannot_confirm", func(t *testing.T) {
		revSvc := aiservice.NewPendingActionService(db, noopActingIssuer{}, nil)
		revSvc.SetAdminStatusReader(staticAdminStates{active: map[uint64]bool{10: false}})
		pa, err := revSvc.CreatePending(ctx, aiservice.PendingCreateInput{
			UserID: 10, Method: http.MethodPost, Path: "/api/v1/pages",
		})
		if err != nil {
			t.Fatal(err)
		}
		if _, err := revSvc.Confirm(ctx, 10, pa.ActionUID); err == nil {
			t.Fatalf("expected revoked admin confirm to fail")
		} else if st, ok := facing.StatusOf(err); !ok || st != http.StatusForbidden {
			t.Fatalf("expected 403 for disabled admin, got %v (status=%d)", err, st)
		}
	})

	// T05/T06/T10/T12: 控制流、单调事件、预算检查与真假完成校验。
	t.Run("T05_T06_T10_T12_control_events_budget_outcome", func(t *testing.T) {
		if _, err := taskSvc.Control(ctx, 10, created.ID, &aidto.TaskControlReq{Action: "pause", Reason: "manual"}); err != nil {
			t.Fatalf("pause failed: %v", err)
		}
		resumed, err := taskSvc.Control(ctx, 10, created.ID, &aidto.TaskControlReq{Action: "resume"})
		if err != nil || resumed.Status != aiservice.TaskStatusQueued {
			t.Fatalf("resume failed: %v resp=%+v", err, resumed)
		}
		// 部分成功不得报告 completed
		partial, err := taskSvc.ReconcileOutcome(ctx, 10, created.ID, 4, 2, 0, "2 failed")
		if err != nil || partial.Status != aiservice.TaskStatusPartialCompleted {
			t.Fatalf("expected partial_completed, got %v %+v", err, partial)
		}
		// 未知结果必须进入 reconciling
		rec, err := taskSvc.ReconcileOutcome(ctx, 10, created.ID, 1, 0, 1, "timeout unknown")
		if err != nil || rec.Status != aiservice.TaskStatusReconciling {
			t.Fatalf("expected reconciling, got %v %+v", err, rec)
		}
		events, err := taskSvc.EventsAfter(ctx, 10, created.ID, 0, 100)
		if err != nil || len(events) < 5 {
			t.Fatalf("expected >=5 monotonic events, got len=%d err=%v", len(events), err)
		}
		for i := 1; i < len(events); i++ {
			if events[i].Seq <= events[i-1].Seq {
				t.Fatalf("events not strictly monotonic: %d <= %d", events[i].Seq, events[i-1].Seq)
			}
		}
		if exceeded, reason := aiservice.CheckBudget(aidto.TaskBudgetConfig{MaxAutoRevision: 3}, aidto.TaskUsage{AutoRevisions: 3, UnknownCostCount: 1}); !exceeded || reason != "max_auto_revisions_exceeded" {
			t.Fatalf("expected budget exceeded on auto revision limit, got %v %s", exceeded, reason)
		}
	})

	// T08: 租约代次防迟到回写。
	t.Run("T08_lease_epoch_protects_step_writeback", func(t *testing.T) {
		tm := aimodel.NewTaskModel(db)
		stepID := "00000000-0000-4000-8000-000000000101"
		if err := db.Create(&aimodel.AITaskStepEntity{
			ID: stepID, TaskID: created.ID, RunID: created.ActiveRunID, StepUID: "step-lease",
			PlanVersion: 1, Deps: "[]", InputJSON: "{}", Status: "queued",
		}).Error; err != nil {
			t.Fatal(err)
		}
		now := time.Now().UTC()
		aff1, epoch1, err := tm.ClaimStep(ctx, stepID, "worker-a", now, now.Add(-1*time.Second))
		if err != nil || aff1 != 1 || epoch1 != 1 {
			t.Fatalf("claim 1 failed: aff=%d epoch=%d err=%v", aff1, epoch1, err)
		}
		aff2, epoch2, err := tm.ClaimStep(ctx, stepID, "worker-b", now, now.Add(time.Minute))
		if err != nil || aff2 != 1 || epoch2 != 2 {
			t.Fatalf("claim 2 failed: aff=%d epoch=%d err=%v", aff2, epoch2, err)
		}
		// 旧执行器尝试回写必须被拒绝（affected = 0）。
		staleAff, err := tm.CompleteStepWithEpoch(ctx, stepID, epoch1, "completed", nil, "", now)
		if err != nil || staleAff != 0 {
			t.Fatalf("expected stale epoch writeback rejected, got aff=%d err=%v", staleAff, err)
		}
		okAff, err := tm.CompleteStepWithEpoch(ctx, stepID, epoch2, "completed", nil, "", now)
		if err != nil || okAff != 1 {
			t.Fatalf("expected valid epoch writeback accepted, got aff=%d err=%v", okAff, err)
		}
	})
}

// 个人工作台允许本人跨工程汇总，指定工程或站点时列表与计数必须同步收窄。
func TestWorkbenchTaskScopeAndPendingOwnership(t *testing.T) {
	db := support.NewMigratedPGTestDB(t)
	ctx := t.Context()
	tasks := aiservice.NewTaskService(db)
	pending := aiservice.NewPendingActionService(db, noopActingIssuer{}, nil)
	type scope struct {
		uid           int64
		project, site string
	}
	scopes := []scope{{10, "p", "a"}, {10, "p", "b"}, {10, "q", "c"}, {11, "p", "a"}}
	var ids []string
	for _, s := range scopes {
		row, err := tasks.Create(ctx, s.uid, &aidto.TaskCreateReq{ProjectID: s.project, SiteID: s.site, Goal: "核对授权范围", SourceEntry: "products_list"})
		if err != nil {
			t.Fatal(err)
		}
		ids = append(ids, row.ID)
	}
	for s, want := range map[scope][]string{
		{10, "", ""}:   ids[:3],
		{10, "p", ""}:  ids[:2],
		{10, "p", "a"}: ids[:1],
		{10, "q", "a"}: nil,
		{11, "p", "a"}: ids[3:],
	} {
		got, err := tasks.ListWithCounts(ctx, s.uid, s.project, s.site, "", "", 20)
		if err != nil {
			t.Fatal(err)
		}
		if len(got.Tasks) != len(want) || got.Running != int64(len(want)) {
			t.Fatalf("范围 %+v 列表或计数错误 %+v", s, got)
		}
		for _, r := range got.Tasks {
			if !slices.Contains(want, r.ID) {
				t.Fatalf("范围 %+v 混入任务 %s", s, r.ID)
			}
		}
	}
	for _, s := range scopes[1:] {
		_, err := pending.CreatePending(ctx, aiservice.PendingCreateInput{TaskID: ids[0], UserID: s.uid, ProjectID: s.project, SiteID: s.site, Method: http.MethodPost, Path: "/api/v1/pages"})
		if code, ok := facing.StatusOf(err); !ok || code != http.StatusForbidden {
			t.Fatalf("不匹配范围 %+v 应拒绝挂接待确认操作，实际 %v", s, err)
		}
	}
	var count int64
	if err := db.Model(&aimodel.AIPendingActionEntity{}).Where("task_id = ?", ids[0]).Count(&count).Error; err != nil || count != 0 {
		t.Fatalf("错误范围留下待确认操作 %d %v", count, err)
	}
	action, err := pending.CreatePending(ctx, aiservice.PendingCreateInput{TaskID: ids[0], UserID: 10, Method: http.MethodPost, Path: "/api/v1/pages"})
	if err != nil || action.ProjectID != "p" || action.SiteID != "a" {
		t.Fatalf("合法操作未继承任务范围 %+v %v", action, err)
	}
	// 决策台账没有独立页面，读取按已定位的任务隔离，并由外键拒绝孤立记录。
	decisions := aimodel.NewTaskModel(db)
	entry := aimodel.AITaskDecisionEntity{ID: uuid.NewString(), DecisionUID: uuid.NewString(), TaskID: ids[0], ActorID: 10, ProjectID: "p", SiteID: "a", NormalizedParams: "{}", TargetObjects: "[]", Status: "pending"}
	add := func() error {
		return db.Transaction(func(tx *gorm.DB) error { return decisions.CreateDecisionTx(tx, &entry) })
	}
	if err := add(); err != nil {
		t.Fatal(err)
	}
	for i, id := range ids {
		rows, err := decisions.ListDecisions(ctx, id)
		if err != nil || i == 0 && (len(rows) != 1 || rows[0].DecisionUID != entry.DecisionUID) || i != 0 && len(rows) != 0 {
			t.Fatalf("任务 %s 的决定范围不符 %+v %v", id, rows, err)
		}
	}
	entry.ID, entry.DecisionUID, entry.TaskID = uuid.NewString(), uuid.NewString(), uuid.NewString()
	if err := add(); err == nil || !strings.Contains(err.Error(), "23503") {
		t.Fatalf("孤立决定未触发外键拒绝 %v", err)
	}
}
