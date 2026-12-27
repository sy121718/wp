package aimodel

import (
	"context"
	"time"

	"go_wp/pkg/pagination"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type Schedule struct {
	ID          string
	MemoryScope `gorm:"embedded"`
	Goal        string
	ProviderKey string
	ModelID     string
	NextRun     time.Time
	EventAfter  time.Time
	EventCursor int64
	Enabled     bool
	LastState   string
	LastTask    *string
	Frequency   string
	Weekday     int
	Workflow    string
	ExpertRef   string
	Version     int64
	RunID       *string
	StartedAt   *time.Time
	FinishedAt  *time.Time
}

func (Schedule) TableName() string { return "ai_schedule" }

func schedules(db *gorm.DB, k MemoryScope) *gorm.DB {
	return db.Model(&Schedule{}).Where("owner_id=? AND project_id=? AND site_id=?", k.OwnerID, k.ProjectID, k.SiteID)
}

func (m *Model) CreateScheduleTx(tx *gorm.DB, r *Schedule) error {
	return tx.Model(&Schedule{}).Create(r).Error
}

func (m *Model) ListSchedules(ctx context.Context, k MemoryScope) ([]Schedule, error) {
	var rows []Schedule
	e := schedules(m.db.WithContext(ctx), k).Where("enabled").Order("next_run,id").Limit(100).Find(&rows).Error
	return rows, e
}

func (m *Model) SchedulePage(ctx context.Context, k MemoryScope, resolve pagination.Range) ([]Schedule, int64, error) {
	q := schedules(m.db.WithContext(ctx), k)
	var total int64
	if err := q.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	if total == 0 {
		return nil, 0, nil
	}
	offset, limit := resolve(total)
	var rows []Schedule
	err := q.Order("enabled DESC,next_run,id").Offset(offset).Limit(limit).Find(&rows).Error
	return rows, total, err
}

func (m *Model) StopSchedule(ctx context.Context, k MemoryScope, id string) (int64, error) {
	r := schedules(m.db.WithContext(ctx), k).Where("id=? AND enabled AND run_id IS NULL", id).Updates(map[string]any{"enabled": false, "version": gorm.Expr("version+1")})
	return r.RowsAffected, r.Error
}

func editableSchedule(tx *gorm.DB, k MemoryScope, id string, version int64) *gorm.DB {
	return schedules(tx, k).Where("id=? AND version=? AND run_id IS NULL", id, version)
}

func (m *Model) UpdateScheduleTx(tx *gorm.DB, r *Schedule, requireUnbound bool) (int64, error) {
	q := editableSchedule(tx, r.MemoryScope, r.ID, r.Version)
	if requireUnbound {
		q = q.Where("expert_ref = ''")
	}
	q = q.Updates(map[string]any{
		"event_after":  gorm.Expr("CASE WHEN frequency=? THEN event_after ELSE ? END", r.Frequency, r.EventAfter),
		"event_cursor": gorm.Expr("CASE WHEN frequency=? THEN event_cursor ELSE 0 END", r.Frequency),
		"last_state":   gorm.Expr("CASE WHEN frequency=? AND workflow=? AND last_state<>'expert_invalid' THEN last_state ELSE ? END", r.Frequency, r.Workflow, r.LastState),
		"last_task":    gorm.Expr("CASE WHEN frequency=? AND workflow=? THEN last_task ELSE NULL END", r.Frequency, r.Workflow),
		"expert_ref":   r.ExpertRef,
		"goal":         r.Goal, "frequency": r.Frequency, "weekday": r.Weekday, "workflow": r.Workflow, "next_run": r.NextRun,
		"provider_key": r.ProviderKey, "model_id": r.ModelID, "version": gorm.Expr("version+1")})
	return q.RowsAffected, q.Error
}

func (m *Model) DeleteSchedule(ctx context.Context, k MemoryScope, id string, version int64) (int64, error) {
	q := editableSchedule(m.db.WithContext(ctx), k, id, version).Delete(&Schedule{})
	return q.RowsAffected, q.Error
}

func (m *TaskModel) LockScheduleTx(tx *gorm.DB, k MemoryScope, id string, version int64) (*Schedule, error) {
	var r Schedule
	err := editableSchedule(tx, k, id, version).Clauses(clause.Locking{Strength: "UPDATE"}).Take(&r).Error
	return &r, err
}

func (m *TaskModel) SetScheduleEnabledTx(tx *gorm.DB, r *Schedule, enabled bool, next time.Time) (int64, error) {
	updates := map[string]any{"enabled": enabled, "next_run": next, "version": gorm.Expr("version+1")}
	if enabled && r.Frequency == "page_live" {
		updates["event_after"] = r.EventAfter
		updates["event_cursor"] = r.EventCursor
		updates["last_state"] = r.LastState
	}
	q := editableSchedule(tx, r.MemoryScope, r.ID, r.Version).Where("enabled<>?", enabled).Updates(updates)
	return q.RowsAffected, q.Error
}

func (m *TaskModel) DueScheduleTx(tx *gorm.DB, now time.Time) (*Schedule, error) {
	var r Schedule
	e := tx.Clauses(clause.Locking{Strength: "UPDATE", Options: "SKIP LOCKED"}).Where("enabled AND run_id IS NULL AND next_run<=?", now).Where("frequency<>? OR last_state IN ?", "page_live", []string{"scheduled", "completed"}).Order("next_run,id").Take(&r).Error
	return &r, e
}

func (m *TaskModel) ReservePageCheckTx(tx *gorm.DB, r *Schedule, now time.Time) (int64, error) {
	q := editableSchedule(tx, r.MemoryScope, r.ID, r.Version).Where("enabled").Updates(map[string]any{"run_id": r.RunID, "started_at": now, "next_run": r.NextRun})
	return q.RowsAffected, q.Error
}

// 空检查不产生一次运行、不覆盖上次报告，也不使已打开的编辑器版本失效。
func (m *TaskModel) FinishIdleCheckTx(tx *gorm.DB, r *Schedule) (int64, error) {
	q := schedules(tx, r.MemoryScope).Where("id=? AND run_id=?", r.ID, r.RunID).Updates(map[string]any{"run_id": nil, "started_at": r.StartedAt})
	return q.RowsAffected, q.Error
}

func (m *TaskModel) AdvanceScheduleTx(tx *gorm.DB, r *Schedule, now time.Time) (int64, error) {
	q := editableSchedule(tx, r.MemoryScope, r.ID, r.Version).Where("enabled").Updates(map[string]any{
		"next_run": r.NextRun, "last_state": r.LastState, "run_id": r.RunID, "started_at": now, "finished_at": nil, "last_task": nil, "version": gorm.Expr("version+1")})
	return q.RowsAffected, q.Error
}

func (m *TaskModel) RecoverStaleSchedules(ctx context.Context, cutoff, now time.Time, state string) error {
	return m.db.WithContext(ctx).Model(&Schedule{}).Where("run_id IS NOT NULL AND started_at < ?", cutoff).
		Updates(map[string]any{"run_id": nil, "last_state": state, "finished_at": now, "version": gorm.Expr("version+1")}).Error
}

func (m *TaskModel) AttachScheduleTaskTx(tx *gorm.DB, r *Schedule, task string) (int64, error) {
	q := schedules(tx, r.MemoryScope).Where("id=? AND run_id=?", r.ID, r.RunID).Updates(map[string]any{"last_task": task, "last_state": r.LastState, "finished_at": nil})
	return q.RowsAffected, q.Error
}

func (m *TaskModel) FinishScheduleTx(tx *gorm.DB, r *Schedule, state string, task *string, now time.Time) (int64, error) {
	q := schedules(tx, r.MemoryScope).Where("id=? AND run_id=?", r.ID, r.RunID).Updates(map[string]any{
		"event_after": r.EventAfter, "event_cursor": r.EventCursor, "last_state": state, "last_task": task, "finished_at": now, "run_id": nil, "version": gorm.Expr("version+1")})
	return q.RowsAffected, q.Error
}
