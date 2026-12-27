package aimodel

import (
	"context"
	"errors"
	"time"

	"go_wp/pkg/database"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

const (
	tableNameAITask          = "ai_task"
	tableNameAITaskStep      = "ai_task_step"
	tableNameAITaskCandidate = "ai_task_candidate"
	tableNameAITaskEvent     = "ai_task_event"
	tableNameAITaskDecision  = "ai_task_decision"
)

type AITaskEntity struct {
	ID            string    `gorm:"column:id;primaryKey"`
	SessionID     int64     `gorm:"column:session_id"`
	OwnerID       int64     `gorm:"column:owner_id"`
	ProjectID     string    `gorm:"column:project_id"`
	SiteID        string    `gorm:"column:site_id"`
	Lang          string    `gorm:"column:lang"`
	SourceEntry   string    `gorm:"column:source_entry"`
	SourceContext string    `gorm:"column:source_context"`
	Goal          string    `gorm:"column:goal"`
	Forbidden     string    `gorm:"column:forbidden"`
	Acceptance    string    `gorm:"column:acceptance"`
	PlanVersion   int       `gorm:"column:plan_version"`
	PlanJSON      string    `gorm:"column:plan_json"`
	Status        string    `gorm:"column:status"`
	StopReason    string    `gorm:"column:stop_reason"`
	BudgetConfig  string    `gorm:"column:budget_config"`
	UsageJSON     string    `gorm:"column:usage_json"`
	ActiveRunID   string    `gorm:"column:active_run_id"`
	NextSeq       int64     `gorm:"column:next_seq"`
	CreateTime    time.Time `gorm:"column:create_time;autoCreateTime"`
	UpdateTime    time.Time `gorm:"column:update_time;autoUpdateTime"`
}

func (AITaskEntity) TableName() string { return tableNameAITask }

type AITaskStepEntity struct {
	ID             string     `gorm:"column:id;primaryKey"`
	TaskID         string     `gorm:"column:task_id"`
	RunID          string     `gorm:"column:run_id"`
	StepUID        string     `gorm:"column:step_uid"`
	PlanVersion    int        `gorm:"column:plan_version"`
	Deps           string     `gorm:"column:deps"`
	ToolName       string     `gorm:"column:tool_name"`
	InputVersion   string     `gorm:"column:input_version"`
	InputJSON      string     `gorm:"column:input_json"`
	Status         string     `gorm:"column:status"`
	Attempt        int        `gorm:"column:attempt"`
	LeaseOwner     string     `gorm:"column:lease_owner"`
	LeaseEpoch     int64      `gorm:"column:lease_epoch"`
	LeaseUntil     *time.Time `gorm:"column:lease_until"`
	IdempotencyKey string     `gorm:"column:idempotency_key"`
	ResultRef      *string    `gorm:"column:result_ref"`
	ErrorKind      string     `gorm:"column:error_kind"`
	CreateTime     time.Time  `gorm:"column:create_time;autoCreateTime"`
	UpdateTime     time.Time  `gorm:"column:update_time;autoUpdateTime"`
}

func (AITaskStepEntity) TableName() string { return tableNameAITaskStep }

type AITaskCandidateEntity struct {
	ID               string     `gorm:"column:id;primaryKey"`
	CandidateUID     string     `gorm:"column:candidate_uid"`
	TaskID           string     `gorm:"column:task_id"`
	TargetType       string     `gorm:"column:target_type"`
	TargetID         string     `gorm:"column:target_id"`
	BaseVersion      int64      `gorm:"column:base_version"`
	LocalEditSeq     int64      `gorm:"column:local_edit_seq"`
	CandidateVersion int        `gorm:"column:candidate_version"`
	DocumentJSON     string     `gorm:"column:document_json"`
	DiffJSON         string     `gorm:"column:diff_json"`
	SourcesJSON      string     `gorm:"column:sources_json"`
	ReviewStatus     string     `gorm:"column:review_status"`
	ReviewJSON       *string    `gorm:"column:review_json"`
	ScopeJSON        string     `gorm:"column:scope_json"`
	Status           string     `gorm:"column:status"`
	ExpiresAt        *time.Time `gorm:"column:expires_at"`
	CreateTime       time.Time  `gorm:"column:create_time;autoCreateTime"`
	UpdateTime       time.Time  `gorm:"column:update_time;autoUpdateTime"`
}

func (AITaskCandidateEntity) TableName() string { return tableNameAITaskCandidate }

type AITaskEventEntity struct {
	ID           int64     `gorm:"column:id;primaryKey"`
	TaskID       string    `gorm:"column:task_id"`
	Seq          int64     `gorm:"column:seq"`
	EventKind    string    `gorm:"column:event_kind"`
	StepUID      string    `gorm:"column:step_uid"`
	PlanVersion  int       `gorm:"column:plan_version"`
	PayloadJSON  string    `gorm:"column:payload_json"`
	SensitiveRef string    `gorm:"column:sensitive_ref"`
	CreateTime   time.Time `gorm:"column:create_time;autoCreateTime"`
}

func (AITaskEventEntity) TableName() string { return tableNameAITaskEvent }

type AITaskDecisionEntity struct {
	ID                    string     `gorm:"column:id;primaryKey"`
	DecisionUID           string     `gorm:"column:decision_uid"`
	TaskID                string     `gorm:"column:task_id"`
	ActionUID             string     `gorm:"column:action_uid"`
	CandidateVersion      int        `gorm:"column:candidate_version"`
	ExpectedTargetVersion int64      `gorm:"column:expected_target_version"`
	ActorID               int64      `gorm:"column:actor_id"`
	ProjectID             string     `gorm:"column:project_id"`
	SiteID                string     `gorm:"column:site_id"`
	NormalizedParams      string     `gorm:"column:normalized_params"`
	TargetObjects         string     `gorm:"column:target_objects"`
	Status                string     `gorm:"column:status"`
	ReceiptJSON           *string    `gorm:"column:receipt_json"`
	VerifyJSON            *string    `gorm:"column:verify_json"`
	ReconcileJSON         *string    `gorm:"column:reconcile_json"`
	ExpiresAt             *time.Time `gorm:"column:expires_at"`
	DecidedAt             *time.Time `gorm:"column:decided_at"`
	CreateTime            time.Time  `gorm:"column:create_time;autoCreateTime"`
	UpdateTime            time.Time  `gorm:"column:update_time;autoUpdateTime"`
}

func (AITaskDecisionEntity) TableName() string { return tableNameAITaskDecision }

type TaskModel struct {
	db *gorm.DB
}

func NewTaskModel(db *gorm.DB) *TaskModel {
	return &TaskModel{db: db}
}

func (m *TaskModel) DB() *gorm.DB { return m.db }

func (m *TaskModel) CreateTx(tx *gorm.DB, row *AITaskEntity) error {
	return tx.Create(row).Error
}

func (m *TaskModel) GetByID(ctx context.Context, id string) (*AITaskEntity, error) {
	if m == nil || m.db == nil {
		return nil, errors.New("task db unavailable")
	}
	return m.GetByIDTx(m.db.WithContext(ctx), id)
}

func (m *TaskModel) GetByIDTx(tx *gorm.DB, id string) (*AITaskEntity, error) {
	var row AITaskEntity
	if err := tx.Where("id = ?", id).Take(&row).Error; err != nil {
		return nil, err
	}
	return &row, nil
}

func (m *TaskModel) GetForUpdateTx(tx *gorm.DB, id string) (*AITaskEntity, error) {
	var row AITaskEntity
	if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("id = ?", id).Take(&row).Error; err != nil {
		return nil, err
	}
	return &row, nil
}

func (m *TaskModel) UpdateFieldsTx(tx *gorm.DB, id string, fields map[string]any) error {
	return tx.Model(&AITaskEntity{}).Where("id = ?", id).Updates(fields).Error
}

func (m *TaskModel) ListByOwner(ctx context.Context, ownerID int64, projectID, siteID, status string, limit int) ([]AITaskEntity, error) {
	if m == nil || m.db == nil {
		return nil, errors.New("task db unavailable")
	}
	if limit <= 0 || limit > 100 {
		limit = 30
	}
	q := m.db.WithContext(ctx).Where("owner_id = ?", ownerID)
	if projectID != "" {
		q = q.Where("project_id = ?", projectID)
	}
	if siteID != "" {
		q = q.Where("site_id = ?", siteID)
	}
	if status != "" {
		q = q.Where("status = ?", status)
	}
	var rows []AITaskEntity
	err := q.Order("update_time DESC").Limit(limit).Find(&rows).Error
	return rows, err
}

// TaskListScope 给列表和角标使用相同的可见范围，经营报告严格匹配站点。
type TaskListScope struct {
	OwnerID           int64
	ProjectID, SiteID string
	Sources, Previews []string
}

func (m *TaskModel) visibleTasks(ctx context.Context, f TaskListScope) *gorm.DB {
	q := m.db.WithContext(ctx).Table(tableNameAITask+" AS t").
		Joins("LEFT JOIN "+tableNameAISession+" AS s ON s.id = t.session_id").
		Where("t.owner_id = ?", f.OwnerID)
	if f.ProjectID != "" {
		q = q.Where("t.project_id = ?", f.ProjectID)
	}
	if f.SiteID != "" {
		q = q.Where("t.site_id = ?", f.SiteID)
	}
	if len(f.Sources) == 0 {
		return q.Where("t.source_entry <> 'operation'")
	}
	return q.Where(`(t.source_entry <> 'operation' OR
        (t.site_id = ? AND t.source_context->>'source' IN ? AND
            (t.source_context->>'mode' IN ('plan','proactive') OR
             (t.source_context->>'mode'='preview' AND t.source_context->>'kind' IN ?))))`, f.SiteID, f.Sources, f.Previews)
}

func (m *TaskModel) ScheduleReportIDs(ctx context.Context, f TaskListScope, ids []string) ([]string, error) {
	var visible []string
	err := m.visibleTasks(ctx, f).Where("t.id IN ? AND t.source_entry='operation' AND t.source_context->>'mode'='proactive'", ids).Pluck("t.id", &visible).Error
	return visible, err
}

func (m *TaskModel) ListByOwnerWithArchive(ctx context.Context, f TaskListScope, statuses []string, archivedFilter string, limit int) ([]AITaskEntity, map[int64]bool, int64, error) {
	if m == nil || m.db == nil {
		return nil, nil, 0, errors.New("task db unavailable")
	}
	if limit <= 0 || limit > 100 {
		limit = 30
	}
	base := m.visibleTasks(ctx, f)
	var archivedCount int64
	if err := base.Session(&gorm.Session{}).
		Where("COALESCE(s.status, 1) = 0").
		Count(&archivedCount).Error; err != nil {
		return nil, nil, 0, err
	}

	q := base.Session(&gorm.Session{})
	switch archivedFilter {
	case "1", "true", "archived":
		q = q.Where("COALESCE(s.status, 1) = 0")
	case "all":
	default:
		q = q.Where("COALESCE(s.status, 1) <> 0")
	}
	if len(statuses) != 0 {
		q = q.Where("t.status IN ?", statuses)
	}
	type taskWithArchive struct {
		AITaskEntity
		SessionStatus int16 `gorm:"column:session_status"`
	}
	var joined []taskWithArchive
	if err := q.Select("t.*, COALESCE(s.status, 1) AS session_status").
		Order("t.update_time DESC").
		Limit(limit).
		Scan(&joined).Error; err != nil {
		return nil, nil, 0, err
	}
	rows := make([]AITaskEntity, 0, len(joined))
	archivedMap := make(map[int64]bool, len(joined))
	for i := range joined {
		rows = append(rows, joined[i].AITaskEntity)
		if joined[i].SessionID > 0 {
			archivedMap[joined[i].SessionID] = joined[i].SessionStatus == 0
		}
	}
	return rows, archivedMap, archivedCount, nil
}

func (m *TaskModel) CountByOwnerStatus(ctx context.Context, f TaskListScope) (map[string]int64, error) {
	if m == nil || m.db == nil {
		return nil, errors.New("task db unavailable")
	}
	type row struct {
		Status string `gorm:"column:status"`
		Cnt    int64  `gorm:"column:cnt"`
	}
	q := m.visibleTasks(ctx, f).Select("t.status, count(*) AS cnt").
		Where("COALESCE(s.status, 1) <> 0")
	var rows []row
	if err := q.Group("t.status").Scan(&rows).Error; err != nil {
		return nil, err
	}
	out := make(map[string]int64, len(rows))
	for _, r := range rows {
		out[r.Status] = r.Cnt
	}
	return out, nil
}

// SetSessionArchivedTx 将任务对应的 ai_session 状态在活跃(1)与归档(0)间切换；若任务尚未挂接会话则先建一条会话。
func (m *TaskModel) SetSessionArchivedTx(tx *gorm.DB, task *AITaskEntity, ownerID int64, archived bool) (int64, error) {
	status := int16(1)
	if archived {
		status = 0
	}
	sid := task.SessionID
	now := time.Now().UTC()
	if sid <= 0 {
		key := "wb-task:" + task.ID
		var existing AISessionEntity
		err := tx.Where("session_key = ?", key).First(&existing).Error
		switch {
		case err == nil:
			sid = existing.ID
		case !errors.Is(err, gorm.ErrRecordNotFound):
			return 0, err
		default:
			title := task.Goal
			if r := []rune(title); len(r) > 80 {
				title = string(r[:80])
			}
			sess := &AISessionEntity{
				SessionKey: key,
				Title:      title,
				Status:     status,
				NextSeq:    1,
				Version:    1,
				CreateBy:   ownerID,
				UpdateBy:   ownerID,
				CreateTime: now,
				UpdateTime: now,
			}
			if err := tx.Create(sess).Error; err != nil {
				return 0, err
			}
			sid = sess.ID
		}
		if err := tx.Model(&AITaskEntity{}).Where("id = ?", task.ID).
			Updates(map[string]any{"session_id": sid, "update_time": now}).Error; err != nil {
			return 0, err
		}
	}
	res := tx.Model(&AISessionEntity{}).Where("id = ? AND create_by = ?", sid, ownerID).Updates(map[string]any{
		"status":      status,
		"version":     gorm.Expr("version + 1"),
		"update_by":   ownerID,
		"update_time": now,
	})
	if res.Error != nil {
		return 0, res.Error
	}
	if res.RowsAffected != 1 {
		return 0, gorm.ErrRecordNotFound
	}
	return sid, nil
}

// AttachSession 只允许本轮绑定本人刚追加过事件的会话，拒绝旧轮次覆盖和跨会话重绑。
func (m *TaskModel) AttachSession(ctx context.Context, ownerID int64, taskID, run string, sessionID int64) (bool, error) {
	db := m.db.WithContext(ctx)
	owned := db.Model(&AISessionEntity{}).Where("id = ? AND create_by = ?", sessionID, ownerID).Select("1")
	res := db.Model(&AITaskEntity{}).
		Where("id = ? AND owner_id = ? AND active_run_id = ? AND status = ?", taskID, ownerID, run, "running").
		Where("session_id IN ? AND EXISTS (?)", []int64{0, sessionID}, owned).
		Updates(map[string]any{"session_id": sessionID, "update_time": time.Now().UTC()})
	return res.RowsAffected == 1, res.Error
}

// UpdateTaskStatusTx 在事务内更新任务状态与更新时间。
func (m *TaskModel) UpdateTaskStatusTx(tx *gorm.DB, taskID, status string) error {
	return tx.Model(&AITaskEntity{}).Where("id = ?", taskID).Updates(map[string]any{
		"status":      status,
		"update_time": time.Now().UTC(),
	}).Error
}

// AppendEventTx 在事务内锁任务行并分配单调递增序号写入 ai_task_event（纯 GORM 无裸 SQL）。
func (m *TaskModel) AppendEventTx(tx *gorm.DB, taskID, kind, stepUID string, planVersion int, payloadJSON, sensitiveRef string) (*AITaskEventEntity, error) {
	ent, err := m.GetForUpdateTx(tx, taskID)
	if err != nil {
		return nil, err
	}
	return m.AppendLockedEventTx(tx, ent, kind, stepUID, planVersion, payloadJSON, sensitiveRef)
}

// AppendLockedEventTx 要求调用方已在当前事务对任务加行锁，用于先检查执行代次再写事件。
func (m *TaskModel) AppendLockedEventTx(tx *gorm.DB, ent *AITaskEntity, kind, stepUID string, planVersion int, payloadJSON, sensitiveRef string) (*AITaskEventEntity, error) {
	taskID := ent.ID
	seq := ent.NextSeq
	if seq <= 0 {
		seq = 1
	}
	if err := tx.Model(&AITaskEntity{}).Where("id = ?", taskID).Updates(map[string]any{
		"next_seq":    seq + 1,
		"update_time": time.Now().UTC(),
	}).Error; err != nil {
		return nil, err
	}
	if payloadJSON == "" {
		payloadJSON = "{}"
	}
	ev := &AITaskEventEntity{
		TaskID:       taskID,
		Seq:          seq,
		EventKind:    kind,
		StepUID:      stepUID,
		PlanVersion:  planVersion,
		PayloadJSON:  payloadJSON,
		SensitiveRef: sensitiveRef,
	}
	if err := tx.Create(ev).Error; err != nil {
		return nil, err
	}
	ent.NextSeq = seq + 1
	return ev, nil
}

func (m *TaskModel) ListEventsAfter(ctx context.Context, taskID string, afterSeq int64, limit int) ([]AITaskEventEntity, error) {
	if limit <= 0 || limit > 200 {
		limit = 100
	}
	var rows []AITaskEventEntity
	err := m.db.WithContext(ctx).
		Where("task_id = ? AND seq > ?", taskID, afterSeq).
		Order("seq ASC").Limit(limit).Find(&rows).Error
	return rows, err
}

func (m *TaskModel) CreateStepTx(tx *gorm.DB, step *AITaskStepEntity) error {
	return tx.Create(step).Error
}

func (m *TaskModel) ListSteps(ctx context.Context, taskID string) ([]AITaskStepEntity, error) {
	var rows []AITaskStepEntity
	err := m.db.WithContext(ctx).Where("task_id = ?", taskID).Order("create_time ASC, step_uid ASC").Find(&rows).Error
	return rows, err
}

// ClaimStep 原子领取可运行或租约已过期的步骤，自增 lease_epoch（纯 GORM 行锁事务无裸 SQL）。
func (m *TaskModel) ClaimStep(ctx context.Context, stepID, owner string, now, leaseUntil time.Time) (int64, int64, error) {
	type claimResult struct{ affected, epoch int64 }
	got, err := database.WithTx(ctx, m.db, func(tx *gorm.DB) (claimResult, error) {
		var row AITaskStepEntity
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("id = ?", stepID).Take(&row).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return claimResult{}, nil
			}
			return claimResult{}, err
		}
		claimable := row.Status == "queued" || (row.Status == "running" && row.LeaseUntil != nil && !row.LeaseUntil.After(now))
		if !claimable {
			return claimResult{}, nil
		}
		nextEpoch := row.LeaseEpoch + 1
		res := tx.Model(&AITaskStepEntity{}).
			Where("id = ? AND lease_epoch = ?", stepID, row.LeaseEpoch).
			Updates(map[string]any{
				"status":      "running",
				"lease_owner": owner,
				"lease_epoch": nextEpoch,
				"lease_until": leaseUntil,
				"attempt":     row.Attempt + 1,
				"update_time": now,
			})
		if res.Error != nil {
			return claimResult{}, res.Error
		}
		if res.RowsAffected > 0 {
			return claimResult{affected: res.RowsAffected, epoch: nextEpoch}, nil
		}
		return claimResult{}, nil
	})
	return got.affected, got.epoch, err
}

// CompleteStepWithEpoch 严格校验 lease_epoch 才允许回写步骤终态，防旧执行器覆盖。
func (m *TaskModel) CompleteStepWithEpoch(ctx context.Context, stepID string, expectedEpoch int64, status string, resultRef *string, errorKind string, now time.Time) (int64, error) {
	res := m.db.WithContext(ctx).Model(&AITaskStepEntity{}).
		Where("id = ? AND lease_epoch = ?", stepID, expectedEpoch).
		Updates(map[string]any{
			"status":      status,
			"result_ref":  resultRef,
			"error_kind":  errorKind,
			"lease_until": nil,
			"update_time": now,
		})
	return res.RowsAffected, res.Error
}

func (m *TaskModel) CreateCandidateTx(tx *gorm.DB, c *AITaskCandidateEntity) error {
	return tx.Create(c).Error
}

func (m *TaskModel) ListCandidates(ctx context.Context, taskID string) ([]AITaskCandidateEntity, error) {
	var rows []AITaskCandidateEntity
	err := m.db.WithContext(ctx).Where("task_id = ?", taskID).Order("candidate_version DESC").Find(&rows).Error
	return rows, err
}

func (m *TaskModel) GetLatestCandidate(ctx context.Context, taskID string) (*AITaskCandidateEntity, error) {
	var row AITaskCandidateEntity
	err := m.db.WithContext(ctx).Where("task_id = ?", taskID).Order("candidate_version DESC").Take(&row).Error
	if err != nil {
		return nil, err
	}
	return &row, nil
}

func (m *TaskModel) GetLatestCandidateTx(tx *gorm.DB, taskID string) (*AITaskCandidateEntity, error) {
	var row AITaskCandidateEntity
	err := tx.Where("task_id = ?", taskID).Order("candidate_version DESC").Take(&row).Error
	if err != nil {
		return nil, err
	}
	return &row, nil
}

func (m *TaskModel) UpdateCandidateReviewTx(tx *gorm.DB, candidateUID, reviewStatus string, reviewJSON *string) error {
	return tx.Model(&AITaskCandidateEntity{}).
		Where("candidate_uid = ?", candidateUID).
		Updates(map[string]any{"review_status": reviewStatus, "review_json": reviewJSON, "update_time": time.Now().UTC()}).Error
}

func (m *TaskModel) CreateDecisionTx(tx *gorm.DB, d *AITaskDecisionEntity) error {
	return tx.Create(d).Error
}

func (m *TaskModel) ListDecisions(ctx context.Context, taskID string) ([]AITaskDecisionEntity, error) {
	var rows []AITaskDecisionEntity
	err := m.db.WithContext(ctx).Where("task_id = ?", taskID).Order("create_time DESC").Find(&rows).Error
	return rows, err
}

// ListStaleRunningSteps 返回租约已过期的 running 步骤，供单一恢复器回收。
func (m *TaskModel) ListStaleRunningSteps(ctx context.Context, now time.Time, limit int) ([]AITaskStepEntity, error) {
	if limit <= 0 || limit > 100 {
		limit = 50
	}
	var rows []AITaskStepEntity
	err := m.db.WithContext(ctx).
		Where("status = ? AND lease_until IS NOT NULL AND lease_until <= ?", "running", now).
		Order("lease_until ASC").Limit(limit).Find(&rows).Error
	return rows, err
}

// Metrics 聚合可观测报表指标（Q04）。
func (m *TaskModel) Metrics(ctx context.Context, projectID, siteID string) (map[string]int64, error) {
	type cntRow struct {
		Status string `gorm:"column:status"`
		Cnt    int64  `gorm:"column:cnt"`
	}
	q := m.db.WithContext(ctx).Model(&AITaskEntity{}).Select("status, count(*) AS cnt")
	if projectID != "" {
		q = q.Where("project_id = ?", projectID)
	}
	if siteID != "" {
		q = q.Where("site_id = ?", siteID)
	}
	var rows []cntRow
	if err := q.Group("status").Scan(&rows).Error; err != nil {
		return nil, err
	}
	out := make(map[string]int64, len(rows))
	for _, r := range rows {
		out[r.Status] = r.Cnt
	}
	return out, nil
}

func (m *TaskModel) LatestBySessionTx(tx *gorm.DB, owner, session int64) (*AITaskEntity, error) {
	var t AITaskEntity
	err := tx.Where("owner_id = ? AND session_id = ?", owner, session).Order("create_time DESC, id DESC").Take(&t).Error
	return &t, err
}

// LockInterruptedTx 查找超过整轮硬超时且未结算的交互任务。
func (m *TaskModel) LockInterruptedTx(tx *gorm.DB, before time.Time) ([]AITaskEntity, error) {
	var rows []AITaskEntity
	err := tx.Clauses(clause.Locking{Strength: "UPDATE", Options: "SKIP LOCKED"}).Where("status = ? AND active_run_id <> ? AND update_time < ?", "running", "", before).Order("update_time").Limit(20).Find(&rows).Error
	return rows, err
}

// LockExpiredConfirmationsTx 批量领取待结算的超时任务，跳过正在被人工处理的任务。
func (m *TaskModel) LockExpiredConfirmationsTx(tx *gorm.DB, now time.Time) ([]AITaskEntity, error) {
	var tasks []AITaskEntity
	expired := tx.Model(&AIPendingActionEntity{}).Select("1").
		Where("task_id = ai_task.id AND step_uid = ai_task.active_run_id AND status = ? AND expires_at <= ?", "pending", now)
	err := tx.Clauses(clause.Locking{Strength: "UPDATE", Options: "SKIP LOCKED"}).
		Where("status = ? AND EXISTS (?)", "waiting_confirm", expired).
		Order("update_time").Limit(20).Find(&tasks).Error
	return tasks, err
}

// RecentGoalsByScope 读取同账号、同工程、同站点作用域下的近期工作台任务目标（严格等值匹配，不跨范围回退）。
func (m *TaskModel) RecentGoalsByScope(ctx context.Context, ownerID int64, projectID, siteID string, limit int) ([]AITaskEntity, error) {
	if m == nil || m.db == nil {
		return nil, errors.New("task db unavailable")
	}
	if limit <= 0 {
		limit = 40
	}
	if limit > 100 {
		limit = 100
	}
	var rows []AITaskEntity
	err := m.db.WithContext(ctx).
		Select("id, goal, source_entry, status, update_time").
		Where("owner_id = ? AND project_id = ? AND site_id = ? AND source_entry IN ? AND status NOT IN ?",
			ownerID, projectID, siteID, []string{"home_workbench", "workbench"}, []string{"failed", "cancelled"}).
		Order("update_time DESC, id DESC").
		Limit(limit).
		Find(&rows).Error
	return rows, err
}

// EventPayloadsTx 只取当前任务指定类型的载荷，与任务及会话历史使用同一快照。
func (m *TaskModel) EventPayloadsTx(tx *gorm.DB, taskID, kind string) ([]string, error) {
	var payloads []string
	err := tx.Model(&AITaskEventEntity{}).Where("task_id = ? AND event_kind = ?", taskID, kind).Order("seq ASC").Pluck("payload_json", &payloads).Error
	return payloads, err
}
