package aimodel

import (
	"context"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
	"time"
)

type MemoryScope struct {
	OwnerID   int64
	ProjectID string
	SiteID    string
}
type Memory struct {
	MemoryScope `gorm:"embedded"`
	Category    string
	MemoryKey   string
	Content     string
	Version     int64
	UpdateTime  time.Time
}

func (Memory) TableName() string { return "ai_memory" }
func (m *Model) SaveMemory(ctx context.Context, r *Memory) error {
	return m.db.WithContext(ctx).Clauses(clause.OnConflict{OnConstraint: "ai_memory_pkey", DoUpdates: clause.Assignments(map[string]any{"content": r.Content, "version": gorm.Expr("ai_memory.version + 1"), "update_time": r.UpdateTime})}).Create(r).Error
}
func (m *Model) memories(ctx context.Context, k MemoryScope) *gorm.DB {
	return m.db.WithContext(ctx).Where("owner_id = ? AND project_id = ? AND site_id = ?", k.OwnerID, k.ProjectID, k.SiteID)
}
func (m *Model) Memories(ctx context.Context, k MemoryScope, limit int) ([]Memory, error) {
	var rows []Memory
	e := m.memories(ctx, k).Order("update_time DESC, memory_key").Limit(limit).Find(&rows).Error
	return rows, e
}
func (m *Model) ForgetMemory(ctx context.Context, k MemoryScope, category, key string) (int64, error) {
	r := m.memories(ctx, k).Where("category = ? AND memory_key = ?", category, key).Delete(&Memory{})
	return r.RowsAffected, r.Error
}
