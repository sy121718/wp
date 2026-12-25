package aimodel

import (
	"context"
	"time"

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
	Enabled     bool
	LastState   string
	LastTask    *string
}

func (Schedule) TableName() string { return "ai_schedule" }

func (m *Model) CreateSchedule(ctx context.Context, r *Schedule) error {
	return m.db.WithContext(ctx).Create(r).Error
}
func (m *Model) ListSchedules(ctx context.Context, k MemoryScope) ([]Schedule, error) {
	var rows []Schedule
	e := m.db.WithContext(ctx).Where("owner_id=? AND project_id=? AND site_id=? AND enabled", k.OwnerID, k.ProjectID, k.SiteID).Order("next_run,id").Limit(100).Find(&rows).Error
	return rows, e
}
func (m *Model) StopSchedule(ctx context.Context, k MemoryScope, id string) (int64, error) {
	r := m.db.WithContext(ctx).Model(&Schedule{}).Where("owner_id=? AND project_id=? AND site_id=? AND id=? AND enabled", k.OwnerID, k.ProjectID, k.SiteID, id).Update("enabled", false)
	return r.RowsAffected, r.Error
}
func (m *TaskModel) DueScheduleTx(tx *gorm.DB, now time.Time) (*Schedule, error) {
	var r Schedule
	e := tx.Clauses(clause.Locking{Strength: "UPDATE", Options: "SKIP LOCKED"}).Where("enabled AND next_run<=?", now).Order("next_run,id").Take(&r).Error
	return &r, e
}
func (m *TaskModel) AdvanceScheduleTx(tx *gorm.DB, id string, next time.Time, state string) error {
	return tx.Model(&Schedule{}).Where("id=?", id).Updates(map[string]any{"next_run": next, "last_state": state}).Error
}
func (m *TaskModel) FinishSchedule(ctx context.Context, r *Schedule, state string, task *string) error {
	return m.db.WithContext(ctx).Model(&Schedule{}).Where("id=? AND next_run=?", r.ID, r.NextRun).Updates(map[string]any{"last_state": state, "last_task": task}).Error
}
