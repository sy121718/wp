package aimodel

import (
	"context"
	"fmt"

	"gorm.io/gorm"
)

type ExpertFields struct {
	ID                                                                 string `gorm:"primaryKey;default:gen_random_uuid()"`
	Version                                                            int64
	Name, Base, Instructions, Triggers, Background, SkillKey, Reviewer string
	Enabled, Auto                                                      bool
}

type Expert struct {
	MemoryScope  `gorm:"embedded"`
	ExpertFields `gorm:"embedded"`
}

func (Expert) TableName() string { return "ai_expert" }

func scopedExperts(db *gorm.DB, k MemoryScope) *gorm.DB {
	return db.Model(&Expert{}).Where("owner_id = ? AND project_id = ? AND site_id = ?", k.OwnerID, k.ProjectID, k.SiteID)
}

func (m *Model) Experts(ctx context.Context, k MemoryScope, limit int) ([]ExpertFields, error) {
	return m.ExpertsTx(m.db.WithContext(ctx), k, limit)
}

func (m *Model) ExpertsTx(tx *gorm.DB, k MemoryScope, limit int) ([]ExpertFields, error) {
	var rows []ExpertFields
	err := scopedExperts(tx, k).Order("name, id").Limit(limit).Find(&rows).Error
	return rows, err
}

// LockExpertsTx 串行化同范围的新建与触发词修改，包括第一条记录尚不存在的情况。
func (m *Model) LockExpertsTx(tx *gorm.DB, k MemoryScope) error {
	return tx.Exec("SELECT pg_advisory_xact_lock(hashtext('ai_expert'), hashtext(?))", fmt.Sprintf("%d:%s:%s", k.OwnerID, k.ProjectID, k.SiteID)).Error
}

func (m *Model) CreateExpertTx(tx *gorm.DB, k MemoryScope, row ExpertFields) error {
	return tx.Model(&Expert{}).Create(&Expert{MemoryScope: k, ExpertFields: row}).Error
}

func (m *Model) ReplaceExpertTx(tx *gorm.DB, k MemoryScope, row ExpertFields) (int64, error) {
	res := scopedExperts(tx, k).Where("id = ? AND version = ?", row.ID, row.Version).Updates(map[string]any{
		"name": row.Name, "base": row.Base, "instructions": row.Instructions, "triggers": row.Triggers,
		"background": row.Background, "skill_key": row.SkillKey, "reviewer": row.Reviewer, "enabled": row.Enabled, "auto": row.Auto,
		"version": gorm.Expr("version+1"),
	})
	return res.RowsAffected, res.Error
}

func (m *Model) DeleteExpertTx(tx *gorm.DB, k MemoryScope, id string, version int64) (int64, error) {
	res := scopedExperts(tx, k).Where("id = ? AND version = ?", id, version).Delete(&Expert{})
	return res.RowsAffected, res.Error
}
