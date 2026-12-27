package aimodel

import (
	"context"
	"time"

	"go_wp/pkg/pagination"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type MemoryScope struct {
	OwnerID   int64
	ProjectID string
	SiteID    string
}
type Memory struct {
	ID          string `gorm:"column:id;default:gen_random_uuid()"`
	MemoryScope `gorm:"embedded"`
	Category    string
	MemoryKey   string
	Content     string
	Version     int64
	UpdateTime  time.Time
}

func (Memory) TableName() string { return "ai_memory" }
func (m *Model) SaveMemoryTx(tx *gorm.DB, r *Memory) error {
	return tx.Model(&Memory{}).Clauses(clause.OnConflict{OnConstraint: "ai_memory_pkey", Where: clause.Where{Exprs: []clause.Expression{clause.Expr{SQL: "ai_memory.content IS DISTINCT FROM EXCLUDED.content"}}}, DoUpdates: clause.Assignments(map[string]any{"content": r.Content, "version": gorm.Expr("ai_memory.version + 1"), "update_time": r.UpdateTime})}).Create(r).Error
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

func (m *Model) InsertMemory(ctx context.Context, row *Memory) error {
	return m.db.WithContext(ctx).Create(row).Error
}

func (m *Model) UpdateMemory(ctx context.Context, row *Memory) (int64, error) {
	q := m.memories(ctx, row.MemoryScope).Model(&Memory{}).Where("id=? AND version=?", row.ID, row.Version).
		Updates(map[string]any{"category": row.Category, "memory_key": row.MemoryKey, "content": row.Content, "update_time": row.UpdateTime, "version": gorm.Expr("version+1")})
	return q.RowsAffected, q.Error
}

func (m *Model) DeleteMemory(ctx context.Context, k MemoryScope, id string, version int64) (int64, error) {
	return m.DeleteMemoryTx(m.db.WithContext(ctx), k, id, version)
}

func (m *Model) filteredMemories(ctx context.Context, k MemoryScope, category, search string) *gorm.DB {
	q := m.memories(ctx, k).Model(&Memory{})
	if category != "" {
		q = q.Where("category=?", category)
	}
	if search != "" {
		q = q.Where("strpos(lower(memory_key),lower(?))>0 OR strpos(lower(content),lower(?))>0", search, search)
	}
	return q
}

func (m *Model) NamedMemory(ctx context.Context, k MemoryScope, category, key string) (*Memory, error) {
	var row Memory
	result := m.memories(ctx, k).Where("category=? AND memory_key=?", category, key).Limit(1).Find(&row)
	if result.Error != nil || result.RowsAffected == 0 {
		return nil, result.Error
	}
	return &row, nil
}

func (m *Model) SearchMemories(ctx context.Context, k MemoryScope, category, search, excludedID string, resolve pagination.Range) ([]Memory, int64, error) {
	q := m.filteredMemories(ctx, k, category, search)
	if excludedID != "" {
		q = q.Where("id <> ?", excludedID)
	}
	var total int64
	if err := q.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	if total == 0 {
		return nil, 0, nil
	}
	offset, limit := resolve(total)
	var rows []Memory
	err := q.Order("update_time DESC,id").Offset(offset).Limit(limit).Find(&rows).Error
	return rows, total, err
}

type MemorySetting struct {
	MemoryScope `gorm:"embedded"`
	Paused      bool
}

func (MemorySetting) TableName() string { return "ai_memory_setting" }

func (m *Model) MemoryPaused(ctx context.Context, k MemoryScope) (bool, error) {
	var setting MemorySetting
	err := m.memories(ctx, k).Limit(1).Find(&setting).Error
	return setting.Paused, err
}

func (m *Model) PauseMemory(ctx context.Context, k MemoryScope, paused bool) error {
	return m.db.WithContext(ctx).Clauses(clause.OnConflict{OnConstraint: "ai_memory_setting_pkey", DoUpdates: clause.AssignmentColumns([]string{"paused"})}).Create(&MemorySetting{MemoryScope: k, Paused: paused}).Error
}

func (m *Model) LockMemorySettingTx(tx *gorm.DB, k MemoryScope) (bool, error) {
	setting := MemorySetting{MemoryScope: k}
	if err := tx.Model(&MemorySetting{}).Clauses(clause.OnConflict{DoNothing: true}).Create(&setting).Error; err != nil {
		return false, err
	}
	err := tx.Model(&MemorySetting{}).Clauses(clause.Locking{Strength: "UPDATE"}).Where("owner_id=? AND project_id=? AND site_id=?", k.OwnerID, k.ProjectID, k.SiteID).Take(&setting).Error
	return setting.Paused, err
}
func (m *Model) NamedMemoriesTx(tx *gorm.DB, k MemoryScope, key string) ([]Memory, error) {
	var rows []Memory
	err := tx.Model(&Memory{}).Where("owner_id=? AND project_id=? AND site_id=? AND memory_key=?", k.OwnerID, k.ProjectID, k.SiteID, key).Clauses(clause.Locking{Strength: "UPDATE"}).Limit(2).Find(&rows).Error
	return rows, err
}
func (m *Model) DeleteMemoryTx(tx *gorm.DB, k MemoryScope, id string, version int64) (int64, error) {
	q := tx.Model(&Memory{}).Where("owner_id=? AND project_id=? AND site_id=? AND id=? AND version=?", k.OwnerID, k.ProjectID, k.SiteID, id, version).Delete(&Memory{})
	return q.RowsAffected, q.Error
}
