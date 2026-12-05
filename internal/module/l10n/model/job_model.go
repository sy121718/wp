package l10nmodel

import (
	"context"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"go_wp/pkg/rls"
)

// 作业状态。
const (
	JobPending  = "pending"
	JobRunning  = "running"
	JobDone     = "done"
	JobFailed   = "failed"
	JobSkipped  = "skipped"
	JobCanceled = "canceled"
)

// 作业来源。
const (
	JobModeAuto   = "auto"
	JobModeManual = "manual"
	JobModeBatch  = "batch"
)

// Job 是 sys_l10n_job 的一行。
type Job struct {
	ID          string
	ProjectID   string
	EntityType  string
	EntityID    string
	SlotPath    string
	Lang        string
	FieldKind   string
	SourceHash  string
	Mode        string
	Status      string
	Attempt     int
	JobToken    *string
	ProviderKey *string
	Model       *string
	ErrorKey    *string
	OutputBytes *int
	CreateBy    int64
	CreateTime  time.Time
	UpdateTime  time.Time
	StartedAt   *time.Time
	FinishedAt  *time.Time
}

// TableName 对齐 public/schema/tables/sys_l10n_job.sql。
func (Job) TableName() string { return "sys_l10n_job" }

// JobModel 是作业表的读写入单元。
type JobModel struct {
	db *gorm.DB
}

// NewJobModel 构造作业模型。
func NewJobModel(db *gorm.DB) *JobModel { return &JobModel{db: db} }

// InsertIgnoreTx 幂等入队：同一槽位同一源文的活动作业已存在时静默跳过。
//
// 返回 true 表示本次真的插入了一条作业（调用方据此计数与派发）。
func (m *JobModel) InsertIgnoreTx(ctx context.Context, tx *gorm.DB, j Job) (bool, error) {
	if j.ID == "" {
		j.ID = uuid.NewString()
	}
	if j.Status == "" {
		j.Status = JobPending
	}
	res := tx.WithContext(ctx).Clauses(clause.OnConflict{DoNothing: true}).Create(&j)
	return res.RowsAffected > 0, res.Error
}

// ClaimJobsTx 领取最多 limit 条待执行作业（行锁 + SKIP LOCKED，不重复领取）。
func (m *JobModel) ClaimJobsTx(ctx context.Context, tx *gorm.DB, projectID string, limit int) ([]Job, error) {
	if limit <= 0 {
		limit = 1
	}
	var ids []string
	if err := tx.WithContext(ctx).Model(&Job{}).
		Clauses(clause.Locking{Strength: "UPDATE", Options: "SKIP LOCKED"}).
		Where("project_id = ? AND status = ?", projectID, JobPending).
		Order("create_time ASC").Limit(limit).Pluck("id", &ids).Error; err != nil {
		return nil, err
	}
	if len(ids) == 0 {
		return nil, nil
	}
	token := uuid.NewString()
	if err := tx.WithContext(ctx).Model(&Job{}).Where("id IN ?", ids).Updates(map[string]any{
		"status": JobRunning, "job_token": token,
		"started_at": gorm.Expr("now()"), "attempt": gorm.Expr("attempt + 1"),
		"update_time": gorm.Expr("now()"),
	}).Error; err != nil {
		return nil, err
	}
	var jobs []Job
	if err := tx.WithContext(ctx).Where("id IN ?", ids).Find(&jobs).Error; err != nil {
		return nil, err
	}
	return jobs, nil
}

// FinishJobTx 以租约 token 收尾：旧租约（已被重新领取或已取消）写不进去。
func (m *JobModel) FinishJobTx(ctx context.Context, tx *gorm.DB, id, token, status, errorKey string) (bool, error) {
	updates := map[string]any{
		"status": status, "error_key": nilIfEmpty(errorKey),
		"finished_at": gorm.Expr("now()"), "update_time": gorm.Expr("now()"),
	}
	res := tx.WithContext(ctx).Model(&Job{}).
		Where("id = ? AND job_token = ? AND status = ?", id, token, JobRunning).Updates(updates)
	return res.RowsAffected > 0, res.Error
}

// RecordUsageTx 记录实际使用的供应商与模型（成功回调时一并写入）。
func (m *JobModel) RecordUsageTx(ctx context.Context, tx *gorm.DB, id, token, providerKey, model string, outputBytes int) error {
	return tx.WithContext(ctx).Model(&Job{}).
		Where("id = ? AND job_token = ?", id, token).
		Updates(map[string]any{
			"provider_key": nilIfEmpty(providerKey), "model": nilIfEmpty(model),
			"output_bytes": outputBytes,
		}).Error
}

// CancelEntityTx 取消实体下所有活动作业（pending 与 running 都取消，运行中的回调会因状态不匹配被丢弃）。
func (m *JobModel) CancelEntityTx(ctx context.Context, tx *gorm.DB, projectID, entityType, entityID string) (int64, error) {
	res := tx.WithContext(ctx).Model(&Job{}).
		Where("project_id = ? AND entity_type = ? AND entity_id = ? AND status IN ?",
			projectID, entityType, entityID, []string{JobPending, JobRunning}).
		Updates(map[string]any{"status": JobCanceled, "finished_at": gorm.Expr("now()"), "update_time": gorm.Expr("now()")})
	return res.RowsAffected, res.Error
}

// ReclaimStaleTx 把超过租约时长仍未收尾的 running 作业判失败，避免永久占位。
func (m *JobModel) ReclaimStaleTx(ctx context.Context, tx *gorm.DB, projectID string, leaseSeconds int) (int64, error) {
	if leaseSeconds <= 0 {
		leaseSeconds = 900
	}
	res := tx.WithContext(ctx).Model(&Job{}).
		Where("project_id = ? AND status = ? AND started_at < now() - make_interval(secs => ?)", projectID, JobRunning, leaseSeconds).
		Updates(map[string]any{
			"status": JobFailed, "error_key": "l10nJobLease",
			"finished_at": gorm.Expr("now()"), "update_time": gorm.Expr("now()"),
		})
	return res.RowsAffected, res.Error
}

// ActiveJobsTx 读实体下仍在排队/执行的作业，供翻译中心展示「AI 翻译中」。
func (m *JobModel) ActiveJobsTx(ctx context.Context, tx *gorm.DB, projectID, entityType, entityID string) ([]Job, error) {
	var jobs []Job
	err := tx.WithContext(ctx).
		Where("project_id = ? AND entity_type = ? AND entity_id = ? AND status IN ?",
			projectID, entityType, entityID, []string{JobPending, JobRunning}).
		Order("create_time ASC").Find(&jobs).Error
	return jobs, err
}

// ProjectJobs 在工程作用域内读活动作业（供控制器聚合待译数）。
// JobProgressBucket 是 GROUP BY status, error_key 的一行进度事实。
type JobProgressBucket struct {
	Status   string
	ErrorKey string
	Count    int
	Oldest   *time.Time
}

// ProgressBucketsTx 用一条语句取工程内的进度分组计数。
//
// 一条 SQL 就够：GROUP BY status, error_key 是「按 status 分组」的细分，
// 按 status 求和即还原按状态计数，同时顺带给出失败原因分布与最早开始时刻。
// 工程隔离由 RLS 会话变量承担（调用方已在 InProjectScopeTx 内），不拼 project_id 谓词。
func (m *JobModel) ProgressBucketsTx(ctx context.Context, tx *gorm.DB) ([]JobProgressBucket, error) {
	var rows []JobProgressBucket
	err := tx.WithContext(ctx).Model(&Job{}).
		Select("status, COALESCE(error_key, '') AS error_key, count(*) AS count, min(started_at) AS oldest").
		Group("status, error_key").
		Scan(&rows).Error
	if err != nil {
		return nil, err
	}
	return rows, nil
}

func (m *JobModel) ProjectJobs(ctx context.Context, projectID, entityType, entityID string) ([]Job, error) {
	return rls.InProjectScopeTx(ctx, m.db, projectID, func(tx *gorm.DB) ([]Job, error) {
		return m.ActiveJobsTx(ctx, tx, projectID, entityType, entityID)
	})
}

func nilIfEmpty(s string) any {
	if s == "" {
		return nil
	}
	return s
}

// finishedJobStatuses 是终态集合：只有它们可以被保留期清理，pending/running 属活动键。
var finishedJobStatuses = []string{JobDone, JobFailed, JobSkipped, JobCanceled}

// PurgeFinishedTx 删掉早于 cutoff 的终态作业行，返回删除行数（保留期清理用）。
func (m *JobModel) PurgeFinishedTx(ctx context.Context, tx *gorm.DB, projectID string, cutoff time.Time, limit int) (int64, error) {
	if limit <= 0 {
		limit = 500
	}
	var ids []string
	if err := tx.WithContext(ctx).Model(&Job{}).
		Where("project_id = ? AND status IN ? AND update_time < ?", projectID, finishedJobStatuses, cutoff).
		Order("update_time").Limit(limit).Pluck("id", &ids).Error; err != nil {
		return 0, err
	}
	if len(ids) == 0 {
		return 0, nil
	}
	res := tx.WithContext(ctx).Where("project_id = ? AND id IN ?", projectID, ids).Delete(&Job{})
	return res.RowsAffected, res.Error
}
