package aiservice

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"

	aidto "go_wp/internal/module/ai/dto"
	aimodel "go_wp/internal/module/ai/model"
	"go_wp/pkg/enums"
	"go_wp/pkg/facing"
	json "go_wp/pkg/jsonx"
	"go_wp/pkg/queue"
)

const (
	TaskQueueWakeKind = "ai.task.wake"

	TaskStatusQueued           = "queued"
	TaskStatusRunning          = "running"
	TaskStatusWaitingInput     = "waiting_input"
	TaskStatusWaitingConfirm   = "waiting_confirm"
	TaskStatusPaused           = "paused"
	TaskStatusReconciling      = "reconciling"
	TaskStatusCompleted        = "completed"
	TaskStatusPartialCompleted = "partial_completed"
	TaskStatusFailed           = "failed"
	TaskStatusCancelled        = "cancelled"
	TaskStatusTimedOut         = "timed_out"
)

// DefaultTaskBudgetConfig 返回任务书第 1 节建议默认值。
func DefaultTaskBudgetConfig() aidto.TaskBudgetConfig {
	return aidto.TaskBudgetConfig{
		MaxDurationSec:  600,
		MaxModelRounds:  12,
		MaxToolCalls:    40,
		MaxCostUSD:      2.0,
		MaxIdleTurns:    3,
		MaxConcurrency:  3,
		MaxAutoRevision: 3,
	}
}

// TaskService 管理 AI 工作台统一持久任务（单一状态权威、事件流、候选版本、旁问、租约回收与预算检查）。
type TaskService struct {
	model   *aimodel.TaskModel
	pending *aimodel.PendingActionModel
	queue   *queue.PostgresProvider
}

func NewTaskService(db *gorm.DB) *TaskService {
	if db == nil {
		return &TaskService{}
	}
	return &TaskService{
		model:   aimodel.NewTaskModel(db),
		pending: aimodel.NewPendingActionModel(db),
		queue:   queue.NewPostgresProvider(db),
	}
}

// Create 创建持久任务并在同事务内追加首条 created 事件与 sys_jobs 唤醒任务（单一调度归属）。
func (s *TaskService) Create(ctx context.Context, ownerID int64, req *aidto.TaskCreateReq) (*aidto.TaskResp, error) {
	if s == nil || s.model == nil || s.model.DB() == nil {
		return nil, facing.WithStatus(errors.New("task store unavailable"), http.StatusServiceUnavailable)
	}
	if ownerID <= 0 || req == nil || strings.TrimSpace(req.Goal) == "" {
		return nil, facing.WithStatus(facing.New(enums.ErrInvalidParams), http.StatusBadRequest)
	}
	id := uuid.NewString()
	runID := "run-" + uuid.NewString()[:8]
	lang := strings.TrimSpace(req.Lang)
	if lang == "" {
		lang = "zh-CN"
	}
	sourceEntry := strings.TrimSpace(req.SourceEntry)
	if sourceEntry == "" {
		sourceEntry = "workbench"
	}
	srcCtx := normalizeJSONObjectText(req.SourceContext)
	forbidden := nonNilStrings(req.Forbidden)
	acceptance := nonNilStrings(req.Acceptance)
	forbBytes, _ := json.Marshal(forbidden)
	accBytes, _ := json.Marshal(acceptance)
	budget := DefaultTaskBudgetConfig()
	budgetBytes, _ := json.Marshal(budget)
	usageBytes, _ := json.Marshal(aidto.TaskUsage{})
	plan := aidto.TaskPlan{
		Version: 1,
		Summary: RedactSensitiveText(strings.TrimSpace(req.Goal)),
		Steps:   []aidto.TaskPlanStep{},
	}
	planBytes, _ := json.Marshal(plan)

	ent := &aimodel.AITaskEntity{
		ID:            id,
		SessionID:     req.SessionID,
		OwnerID:       ownerID,
		ProjectID:     strings.TrimSpace(req.ProjectID),
		SiteID:        strings.TrimSpace(req.SiteID),
		Lang:          lang,
		SourceEntry:   sourceEntry,
		SourceContext: srcCtx,
		Goal:          RedactSensitiveText(strings.TrimSpace(req.Goal)),
		Forbidden:     string(forbBytes),
		Acceptance:    string(accBytes),
		PlanVersion:   1,
		PlanJSON:      string(planBytes),
		Status:        TaskStatusQueued,
		BudgetConfig:  string(budgetBytes),
		UsageJSON:     string(usageBytes),
		ActiveRunID:   runID,
		NextSeq:       1,
	}

	err := s.model.DB().WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := s.model.CreateTx(tx, ent); err != nil {
			return err
		}
		payload, _ := json.Marshal(map[string]any{
			"status": TaskStatusQueued, "goal": ent.Goal, "sourceEntry": sourceEntry,
			"projectId": ent.ProjectID, "siteId": ent.SiteID,
		})
		if _, err := s.model.AppendEventTx(tx, ent.ID, "task_created", "", 1, string(payload), ""); err != nil {
			return err
		}
		if s.queue != nil {
			wakePayload := map[string]any{"taskId": ent.ID, "runId": runID}
			if err := s.queue.EnqueueTx(ctx, tx, TaskQueueWakeKind, wakePayload, queue.WithUnique(5*time.Minute)); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return taskEntityToDTO(ent), nil
}

// Get 校验所有者后读取任务详情（R04）。
func (s *TaskService) Get(ctx context.Context, ownerID int64, taskID string) (*aidto.TaskResp, error) {
	if s == nil || s.model == nil {
		return nil, facing.WithStatus(errors.New("task store unavailable"), http.StatusServiceUnavailable)
	}
	ent, err := s.model.GetByID(ctx, strings.TrimSpace(taskID))
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, facing.WithStatus(facing.New(enums.ErrNotFound), http.StatusNotFound)
	}
	if err != nil {
		return nil, err
	}
	if ent.OwnerID != ownerID {
		return nil, facing.WithStatus(facing.New(enums.ErrPermissionDenied), http.StatusForbidden)
	}
	return taskEntityToDTO(ent), nil
}

// ListWithCounts 返回当前账号按状态聚合角标与会话列表（默认排除已归档；archived=1 仅已归档，archived=all 全部）。
func (s *TaskService) ListWithCounts(ctx context.Context, ownerID int64, projectID, siteID, status, archived string, limit int) (*aidto.TaskListCountsResp, error) {
	if s == nil || s.model == nil {
		return nil, facing.WithStatus(errors.New("task store unavailable"), http.StatusServiceUnavailable)
	}
	counts, err := s.model.CountByOwnerStatus(ctx, ownerID, strings.TrimSpace(projectID), strings.TrimSpace(siteID))
	if err != nil {
		return nil, err
	}
	rows, archivedMap, archivedCount, err := s.model.ListByOwnerWithArchive(ctx, ownerID, strings.TrimSpace(projectID), strings.TrimSpace(siteID), strings.TrimSpace(status), strings.ToLower(strings.TrimSpace(archived)), limit)
	if err != nil {
		return nil, err
	}
	items := make([]aidto.TaskResp, 0, len(rows))
	for i := range rows {
		dto := *taskEntityToDTO(&rows[i])
		dto.Archived = archivedMap[rows[i].SessionID]
		items = append(items, dto)
	}
	return &aidto.TaskListCountsResp{
		Running:        counts[TaskStatusRunning] + counts[TaskStatusQueued],
		WaitingConfirm: counts[TaskStatusWaitingConfirm],
		WaitingInput:   counts[TaskStatusWaitingInput],
		Paused:         counts[TaskStatusPaused],
		Reconciling:    counts[TaskStatusReconciling],
		Completed:      counts[TaskStatusCompleted] + counts[TaskStatusPartialCompleted],
		Failed:         counts[TaskStatusFailed] + counts[TaskStatusTimedOut],
		ArchivedCount:  archivedCount,
		Tasks:          items,
	}, nil
}

// SetArchived 将工作台会话归档或恢复（复用 ai_session.status：1 进行中 / 0 归档，零表结构变更）。
func (s *TaskService) SetArchived(ctx context.Context, ownerID int64, taskID string, archived bool) (*aidto.TaskResp, error) {
	if s == nil || s.model == nil {
		return nil, facing.WithStatus(errors.New("task store unavailable"), http.StatusServiceUnavailable)
	}
	var out *aidto.TaskResp
	err := s.model.DB().WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		ent, err := s.model.GetForUpdateTx(tx, strings.TrimSpace(taskID))
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return facing.WithStatus(facing.New(enums.ErrNotFound), http.StatusNotFound)
		}
		if err != nil {
			return err
		}
		if ent.OwnerID != ownerID {
			return facing.WithStatus(facing.New(enums.ErrPermissionDenied), http.StatusForbidden)
		}
		sid, err := s.model.SetSessionArchivedTx(tx, ent, ownerID, archived)
		if err != nil {
			return err
		}
		ent.SessionID = sid
		out = taskEntityToDTO(ent)
		out.Archived = archived
		return nil
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

// EventsAfter 校验所有者后返回 seq > afterSeq 的单调事件切片，支持 SSE 断点续传与去重（T06）。
func (s *TaskService) EventsAfter(ctx context.Context, ownerID int64, taskID string, afterSeq int64, limit int) ([]aidto.TaskEventResp, error) {
	if _, err := s.Get(ctx, ownerID, taskID); err != nil {
		return nil, err
	}
	rows, err := s.model.ListEventsAfter(ctx, strings.TrimSpace(taskID), afterSeq, limit)
	if err != nil {
		return nil, err
	}
	out := make([]aidto.TaskEventResp, 0, len(rows))
	for _, r := range rows {
		out = append(out, aidto.TaskEventResp{
			Seq: r.Seq, TaskID: r.TaskID, Kind: r.EventKind, StepUID: r.StepUID,
			PlanVersion: r.PlanVersion, Payload: json.RawMessage(r.PayloadJSON), CreateTime: r.CreateTime,
		})
	}
	return out, nil
}

// RevisePlan 升级计划版本、处理缺口等待（T02）或用户纠偏废弃受影响步骤与旧确认（T04）。
func (s *TaskService) RevisePlan(ctx context.Context, ownerID int64, taskID string, req *aidto.TaskReviseReq) (*aidto.TaskResp, error) {
	if req == nil {
		return nil, facing.WithStatus(facing.New(enums.ErrInvalidParams), http.StatusBadRequest)
	}
	if _, err := s.Get(ctx, ownerID, taskID); err != nil {
		return nil, err
	}
	var updated *aimodel.AITaskEntity
	err := s.model.DB().WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		ent, err := s.model.GetForUpdateTx(tx, taskID)
		if err != nil {
			return err
		}
		if ent.OwnerID != ownerID {
			return facing.WithStatus(facing.New(enums.ErrPermissionDenied), http.StatusForbidden)
		}
		newVer := ent.PlanVersion + 1
		plan := aidto.TaskPlan{
			Version:    newVer,
			Summary:    RedactSensitiveText(req.PlanSummary),
			Steps:      req.Steps,
			GapMessage: RedactSensitiveText(req.GapMessage),
			Missing:    req.Missing,
		}
		if plan.Steps == nil {
			plan.Steps = []aidto.TaskPlanStep{}
		}
		planBytes, _ := json.Marshal(plan)
		nextStatus := ent.Status
		if req.WaitInput {
			nextStatus = TaskStatusWaitingInput
		} else if ent.Status == TaskStatusWaitingInput {
			nextStatus = TaskStatusRunning
		}
		fields := map[string]any{
			"plan_version": newVer,
			"plan_json":    string(planBytes),
			"status":       nextStatus,
			"update_time":  time.Now().UTC(),
		}
		if strings.TrimSpace(req.NewGoal) != "" {
			fields["goal"] = RedactSensitiveText(strings.TrimSpace(req.NewGoal))
		}
		if err := s.model.UpdateFieldsTx(tx, taskID, fields); err != nil {
			return err
		}
		if len(req.DropSteps) > 0 && s.pending != nil {
			if _, err := s.pending.InvalidateByTaskStepsTx(tx, taskID, req.DropSteps, time.Now().UTC()); err != nil {
				return err
			}
		}
		payload, _ := json.Marshal(map[string]any{
			"planVersion": newVer, "status": nextStatus, "droppedSteps": req.DropSteps,
			"gapMessage": plan.GapMessage, "missing": plan.Missing,
		})
		if _, err := s.model.AppendEventTx(tx, taskID, "plan_updated", "", newVer, string(payload), ""); err != nil {
			return err
		}
		updated, err = s.model.GetForUpdateTx(tx, taskID)
		return err
	})
	if err != nil {
		return nil, err
	}
	return taskEntityToDTO(updated), nil
}

// Control 执行暂停 / 恢复 / 取消 / 重试失败项 / 复制为新任务（T05）。
func (s *TaskService) Control(ctx context.Context, ownerID int64, taskID string, req *aidto.TaskControlReq) (*aidto.TaskResp, error) {
	if req == nil {
		return nil, facing.WithStatus(facing.New(enums.ErrInvalidParams), http.StatusBadRequest)
	}
	action := strings.ToLower(strings.TrimSpace(req.Action))
	cur, err := s.Get(ctx, ownerID, taskID)
	if err != nil {
		return nil, err
	}
	if action == "fork" {
		goal := cur.Goal
		if strings.TrimSpace(req.Goal) != "" {
			goal = strings.TrimSpace(req.Goal)
		}
		return s.Create(ctx, ownerID, &aidto.TaskCreateReq{
			SessionID: cur.SessionID, ProjectID: cur.ProjectID, SiteID: cur.SiteID,
			Lang: cur.Lang, SourceEntry: cur.SourceEntry, SourceContext: cur.SourceContext,
			Goal: goal, Forbidden: cur.Forbidden, Acceptance: cur.Acceptance,
		})
	}
	var nextStatus string
	switch action {
	case "pause":
		nextStatus = TaskStatusPaused
	case "resume":
		if cur.Status != TaskStatusPaused && cur.Status != TaskStatusWaitingInput {
			return nil, facing.WithStatus(fmt.Errorf("cannot resume task from %s", cur.Status), http.StatusConflict)
		}
		nextStatus = TaskStatusRunning
	case "cancel":
		nextStatus = TaskStatusCancelled
	case "retry_failed":
		if cur.Status != TaskStatusFailed && cur.Status != TaskStatusPartialCompleted && cur.Status != TaskStatusTimedOut {
			return nil, facing.WithStatus(fmt.Errorf("cannot retry task from %s", cur.Status), http.StatusConflict)
		}
		nextStatus = TaskStatusQueued
	default:
		return nil, facing.WithStatus(facing.New(enums.ErrInvalidParams), http.StatusBadRequest)
	}
	var updated *aimodel.AITaskEntity
	err = s.model.DB().WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		ent, err := s.model.GetForUpdateTx(tx, taskID)
		if err != nil {
			return err
		}
		if ent.OwnerID != ownerID {
			return facing.WithStatus(facing.New(enums.ErrPermissionDenied), http.StatusForbidden)
		}
		fields := map[string]any{
			"status":      nextStatus,
			"stop_reason": RedactSensitiveText(strings.TrimSpace(req.Reason)),
			"update_time": time.Now().UTC(),
		}
		if action == "retry_failed" {
			fields["active_run_id"] = "run-" + uuid.NewString()[:8]
		}
		if err := s.model.UpdateFieldsTx(tx, taskID, fields); err != nil {
			return err
		}
		payload, _ := json.Marshal(map[string]any{"action": action, "status": nextStatus, "reason": RedactSensitiveText(req.Reason)})
		if _, err := s.model.AppendEventTx(tx, taskID, "task_control", "", ent.PlanVersion, string(payload), ""); err != nil {
			return err
		}
		updated, err = s.model.GetForUpdateTx(tx, taskID)
		return err
	})
	if err != nil {
		return nil, err
	}
	return taskEntityToDTO(updated), nil
}

// SideQuestion 处理 /btw 旁问：严格只读快照，不改主任务状态与候选版本（T03）。
func (s *TaskService) SideQuestion(ctx context.Context, ownerID int64, taskID string, req *aidto.TaskSideQuestionReq) (*aidto.TaskSideQuestionResp, error) {
	if req == nil || strings.TrimSpace(req.Question) == "" {
		return nil, facing.WithStatus(facing.New(enums.ErrInvalidParams), http.StatusBadRequest)
	}
	task, err := s.Get(ctx, ownerID, taskID)
	if err != nil {
		return nil, err
	}
	candVer := 0
	if cand, cerr := s.model.GetLatestCandidate(ctx, taskID); cerr == nil && cand != nil {
		candVer = cand.CandidateVersion
	}
	answer := fmt.Sprintf("基于快照（计划 v%d / 候选 v%d）：当前状态为 %s。旁问仅读取当前快照，不会修改主任务或执行写入。", task.PlanVersion, candVer, task.Status)
	return &aidto.TaskSideQuestionResp{
		TaskID:           task.ID,
		SnapshotPlanVer:  task.PlanVersion,
		SnapshotCandVer:  candVer,
		Answer:           answer,
		MutatedMainTask:  false,
		ReadOnlyEnforced: true,
	}, nil
}

// CreateCandidate 保存新候选版本，并自动使旧候选版本关联的待确认动作失效（P03 / S06）。
func (s *TaskService) CreateCandidate(ctx context.Context, ownerID int64, taskID string, req *aidto.TaskCandidateCreateReq) (*aimodel.AITaskCandidateEntity, error) {
	if req == nil {
		return nil, facing.WithStatus(facing.New(enums.ErrInvalidParams), http.StatusBadRequest)
	}
	if _, err := s.Get(ctx, ownerID, taskID); err != nil {
		return nil, err
	}
	var cand *aimodel.AITaskCandidateEntity
	err := s.model.DB().WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		ent, err := s.model.GetForUpdateTx(tx, taskID)
		if err != nil {
			return err
		}
		if ent.OwnerID != ownerID {
			return facing.WithStatus(facing.New(enums.ErrPermissionDenied), http.StatusForbidden)
		}
		nextVer := 1
		if latest, lerr := s.model.GetLatestCandidateTx(tx, taskID); lerr == nil && latest != nil {
			nextVer = latest.CandidateVersion + 1
		}
		exp := time.Now().UTC().Add(24 * time.Hour)
		cand = &aimodel.AITaskCandidateEntity{
			ID:               uuid.NewString(),
			CandidateUID:     "cand-" + uuid.NewString()[:12],
			TaskID:           taskID,
			TargetType:       strings.TrimSpace(req.TargetType),
			TargetID:         strings.TrimSpace(req.TargetID),
			BaseVersion:      req.BaseVersion,
			LocalEditSeq:     req.LocalEditSeq,
			CandidateVersion: nextVer,
			DocumentJSON:     normalizeJSONObjectText(req.DocumentJSON),
			DiffJSON:         normalizeJSONObjectText(req.DiffJSON),
			SourcesJSON:      normalizeJSONArrayText(req.SourcesJSON),
			ReviewStatus:     "unchecked",
			ScopeJSON:        normalizeJSONObjectText(req.ScopeJSON),
			Status:           "active",
			ExpiresAt:        &exp,
		}
		if err := s.model.CreateCandidateTx(tx, cand); err != nil {
			return err
		}
		if s.pending != nil {
			if _, err := s.pending.InvalidateByTaskCandidateTx(tx, taskID, nextVer, time.Now().UTC()); err != nil {
				return err
			}
		}
		payload, _ := json.Marshal(map[string]any{
			"candidateUid": cand.CandidateUID, "candidateVersion": nextVer,
			"targetType": cand.TargetType, "targetId": cand.TargetID,
		})
		if _, err := s.model.AppendEventTx(tx, taskID, "candidate_created", "", ent.PlanVersion, string(payload), ""); err != nil {
			return err
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return cand, nil
}

// RecordSavedEntity 在保存确认后将读回的业务实体 ID、版本与画布续跑链接写入任务事件与候选证据（P04）。
func (s *TaskService) RecordSavedEntity(ctx context.Context, ownerID int64, taskID, entityType, entityID string, version int64, projectID, continueURL string) (*aidto.TaskResp, error) {
	if _, err := s.Get(ctx, ownerID, taskID); err != nil {
		return nil, err
	}
	var updated *aimodel.AITaskEntity
	err := s.model.DB().WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		ent, err := s.model.GetForUpdateTx(tx, taskID)
		if err != nil {
			return err
		}
		if err := s.model.UpdateFieldsTx(tx, taskID, map[string]any{
			"status":      TaskStatusCompleted,
			"stop_reason": "",
			"update_time": time.Now().UTC(),
		}); err != nil {
			return err
		}
		payload, _ := json.Marshal(map[string]any{
			"entityType": entityType, "entityId": entityID, "version": version,
			"projectId": projectID, "continueUrl": continueURL,
		})
		if _, err := s.model.AppendEventTx(tx, taskID, "entity_saved", "", ent.PlanVersion, string(payload), ""); err != nil {
			return err
		}
		updated, err = s.model.GetForUpdateTx(tx, taskID)
		return err
	})
	if err != nil {
		return nil, err
	}
	return taskEntityToDTO(updated), nil
}

// ReconcileOutcome 严格根据业务真实回执决定终态：杜绝模型自称完成而工具失败/部分成功（T12）。
func (s *TaskService) ReconcileOutcome(ctx context.Context, ownerID int64, taskID string, succeeded, failed, unknown int, reason string) (*aidto.TaskResp, error) {
	if _, err := s.Get(ctx, ownerID, taskID); err != nil {
		return nil, err
	}
	finalStatus := TaskStatusCompleted
	switch {
	case unknown > 0:
		finalStatus = TaskStatusReconciling
	case failed > 0 && succeeded > 0:
		finalStatus = TaskStatusPartialCompleted
	case failed > 0 && succeeded == 0:
		finalStatus = TaskStatusFailed
	case succeeded == 0 && failed == 0 && unknown == 0:
		finalStatus = TaskStatusFailed
	}
	var updated *aimodel.AITaskEntity
	err := s.model.DB().WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		ent, err := s.model.GetForUpdateTx(tx, taskID)
		if err != nil {
			return err
		}
		if err := s.model.UpdateFieldsTx(tx, taskID, map[string]any{
			"status": finalStatus, "stop_reason": RedactSensitiveText(reason), "update_time": time.Now().UTC(),
		}); err != nil {
			return err
		}
		payload, _ := json.Marshal(map[string]any{
			"status": finalStatus, "succeeded": succeeded, "failed": failed, "unknown": unknown, "reason": RedactSensitiveText(reason),
		})
		if _, err := s.model.AppendEventTx(tx, taskID, "outcome_verified", "", ent.PlanVersion, string(payload), ""); err != nil {
			return err
		}
		updated, err = s.model.GetForUpdateTx(tx, taskID)
		return err
	})
	if err != nil {
		return nil, err
	}
	return taskEntityToDTO(updated), nil
}

// CheckBudget 校验预算阈值；未知费用不计为 0（T10）。
func CheckBudget(budget aidto.TaskBudgetConfig, usage aidto.TaskUsage) (exceeded bool, reason string) {
	if budget.MaxModelRounds > 0 && usage.ModelRounds >= budget.MaxModelRounds {
		return true, "max_model_rounds_exceeded"
	}
	if budget.MaxToolCalls > 0 && usage.ToolCalls >= budget.MaxToolCalls {
		return true, "max_tool_calls_exceeded"
	}
	if budget.MaxCostUSD > 0 && usage.KnownCostUSD >= budget.MaxCostUSD {
		return true, "max_cost_exceeded"
	}
	if budget.MaxIdleTurns > 0 && usage.IdleTurns >= budget.MaxIdleTurns {
		return true, "max_idle_turns_exceeded"
	}
	if budget.MaxAutoRevision > 0 && usage.AutoRevisions >= budget.MaxAutoRevision {
		return true, "max_auto_revisions_exceeded"
	}
	return false, ""
}

// Metrics 返回任务队列积压、核对中与失败计数（Q04）。
func (s *TaskService) Metrics(ctx context.Context, projectID, siteID string) (*aidto.TaskMetricsResp, error) {
	if s == nil || s.model == nil {
		return nil, facing.WithStatus(errors.New("task store unavailable"), http.StatusServiceUnavailable)
	}
	byStatus, err := s.model.Metrics(ctx, strings.TrimSpace(projectID), strings.TrimSpace(siteID))
	if err != nil {
		return nil, err
	}
	return &aidto.TaskMetricsResp{
		ByStatus:         byStatus,
		BacklogCount:     byStatus[TaskStatusQueued] + byStatus[TaskStatusRunning],
		ReconcilingCount: byStatus[TaskStatusReconciling],
		FailedCount:      byStatus[TaskStatusFailed] + byStatus[TaskStatusTimedOut],
	}, nil
}

// AttachSession 将实际对话会话 ID 绑定到工作台任务（幂等，仅归属人可操作）。
func (s *TaskService) AttachSession(ctx context.Context, ownerID int64, taskID string, sessionID int64) error {
	if s == nil || s.model == nil || sessionID <= 0 {
		return nil
	}
	id := strings.TrimSpace(taskID)
	if id == "" || ownerID <= 0 {
		return nil
	}
	return s.model.AttachSession(ctx, ownerID, id, sessionID)
}

// MarkTurnOutcome 在一轮流式对话结束或需要确认时同步更新任务状态与简洁事件。
func (s *TaskService) MarkTurnOutcome(ctx context.Context, ownerID int64, taskID, status, summary string) error {
	if s == nil || s.model == nil || s.model.DB() == nil {
		return nil
	}
	id := strings.TrimSpace(taskID)
	if id == "" || ownerID <= 0 {
		return nil
	}
	return s.model.DB().WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		ent, err := s.model.GetForUpdateTx(tx, id)
		if err != nil {
			return err
		}
		if ent.OwnerID != ownerID {
			return facing.WithStatus(facing.New(enums.ErrPermissionDenied), http.StatusForbidden)
		}
		if err := s.model.UpdateTaskStatusTx(tx, id, status); err != nil {
			return err
		}
		payload, _ := json.Marshal(map[string]any{
			"status":  status,
			"summary": RedactSensitiveText(strings.TrimSpace(summary)),
		})
		_, err = s.model.AppendEventTx(tx, id, "turn_"+status, "", ent.PlanVersion, string(payload), "")
		return err
	})
}

// RecoverStaleSteps 回收租约已过期的步骤供单一调度器重新领取（T07/T08）。
func (s *TaskService) RecoverStaleSteps(ctx context.Context, workerID string, now time.Time) (int, error) {
	if s == nil || s.model == nil {
		return 0, nil
	}
	stale, err := s.model.ListStaleRunningSteps(ctx, now, 50)
	if err != nil {
		return 0, err
	}
	recovered := 0
	for _, st := range stale {
		affected, _, cerr := s.model.ClaimStep(ctx, st.ID, workerID, now, now.Add(2*time.Minute))
		if cerr == nil && affected > 0 {
			recovered++
		}
	}
	return recovered, nil
}

func taskEntityToDTO(ent *aimodel.AITaskEntity) *aidto.TaskResp {
	if ent == nil {
		return nil
	}
	var forb []string
	var acc []string
	var plan aidto.TaskPlan
	var budget aidto.TaskBudgetConfig
	var usage aidto.TaskUsage
	_ = json.Unmarshal([]byte(ent.Forbidden), &forb)
	_ = json.Unmarshal([]byte(ent.Acceptance), &acc)
	_ = json.Unmarshal([]byte(ent.PlanJSON), &plan)
	_ = json.Unmarshal([]byte(ent.BudgetConfig), &budget)
	_ = json.Unmarshal([]byte(ent.UsageJSON), &usage)
	return &aidto.TaskResp{
		ID: ent.ID, SessionID: ent.SessionID, OwnerID: ent.OwnerID,
		ProjectID: ent.ProjectID, SiteID: ent.SiteID, Lang: ent.Lang,
		SourceEntry: ent.SourceEntry, SourceContext: json.RawMessage(ent.SourceContext),
		Goal: ent.Goal, Forbidden: nonNilStrings(forb), Acceptance: nonNilStrings(acc),
		PlanVersion: ent.PlanVersion, Plan: plan, Status: ent.Status, StopReason: ent.StopReason,
		Budget: budget, Usage: usage, ActiveRunID: ent.ActiveRunID, NextSeq: ent.NextSeq,
		CreateTime: ent.CreateTime, UpdateTime: ent.UpdateTime,
	}
}

func nonNilStrings(in []string) []string {
	if in == nil {
		return []string{}
	}
	return in
}

func normalizeJSONArrayText(raw []byte) string {
	s := strings.TrimSpace(string(raw))
	if s == "" {
		return "[]"
	}
	return s
}
