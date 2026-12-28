package skillmodel

import (
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type RepositoryVersion struct {
	ID          string `gorm:"primaryKey"`
	Scope       `gorm:"embedded"`
	SkillKey    string
	Repository  string
	Entry       string
	Revision    string
	Offline     bool
	ContentHash string
	Name        string
	Description string
	Records     RawJSON
	ActorID     uint64
	ExpiresAt   time.Time
	InstalledAt *time.Time
	Generation  string
	Active      bool
	Enabled     bool
}

func (RepositoryVersion) TableName() string { return "skill_repository_versions" }

func (k Scope) repositories(tx *gorm.DB, omit ...string) *gorm.DB {
	return k.table(tx, "skill_repository_versions", "skill_personal_repository_versions", omit...)
}

func (m *Model) RepositoryCatalogTx(tx *gorm.DB, k Scope) ([]RepositoryVersion, error) {
	var rows []RepositoryVersion
	err := k.repositories(tx, "records").Where("installed_at IS NOT NULL").Order("active DESC,installed_at DESC").Find(&rows).Error
	return rows, err
}

func (m *Model) ActiveRepositoryTx(tx *gorm.DB, k Scope, key string) (*RepositoryVersion, error) {
	var row RepositoryVersion
	err := k.repositories(tx).Where("skill_key = ? AND active", key).Take(&row).Error
	return &row, err
}

func (m *Model) LockRepositoryTx(tx *gorm.DB, k Scope, key string) (*RepositoryVersion, error) {
	var row RepositoryVersion
	res := k.repositories(tx, "records").Clauses(clause.Locking{Strength: "UPDATE"}).Where("skill_key = ? AND active", key).Limit(1).Find(&row)
	return &row, res.Error
}

func (m *Model) LockVersionTx(tx *gorm.DB, k Scope, key, id string) (*RepositoryVersion, error) {
	var row RepositoryVersion
	res := k.repositories(tx, "records").Clauses(clause.Locking{Strength: "UPDATE"}).Where("skill_key = ? AND id = ?", key, id).Take(&row)
	return &row, res.Error
}

func (m *Model) DeletePreviewsTx(tx *gorm.DB, k Scope, actor uint64, now time.Time) error {
	return k.repositories(tx).Where("installed_at IS NULL AND (actor_id = ? OR expires_at <= ?)", actor, now).Delete(&RepositoryVersion{}).Error
}

func (m *Model) CreatePreviewTx(tx *gorm.DB, row *RepositoryVersion) error {
	return row.Scope.repositories(tx).Create(row).Error
}

func (m *Model) RetireVersionTx(tx *gorm.DB, k Scope, id string) error {
	return k.repositories(tx).Where("id = ? AND active", id).Updates(map[string]any{"active": false, "enabled": false}).Error
}

func (m *Model) ActivateVersionTx(tx *gorm.DB, row *RepositoryVersion) error {
	return row.Scope.repositories(tx).Where("id = ?", row.ID).Updates(map[string]any{"active": true, "enabled": row.Enabled, "generation": row.Generation, "installed_at": row.InstalledAt}).Error
}

func (m *Model) ToggleRepositoryTx(tx *gorm.DB, k Scope, key, generation string, enabled bool) (bool, error) {
	res := k.repositories(tx).Where("skill_key = ? AND active", key).Updates(map[string]any{"enabled": enabled, "generation": generation})
	return res.RowsAffected == 1, res.Error
}
