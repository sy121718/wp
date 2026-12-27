package skillmodel

import (
	"context"
	"time"

	"go_wp/pkg/rls"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type RepositoryVersion struct {
	ID          string `gorm:"primaryKey"`
	ProjectID   string
	SkillKey    string
	Repository  string
	Entry       string
	Revision    string
	Offline     bool
	ContentHash string
	Name        string
	Description string
	Records     RawJSON `gorm:"type:jsonb"`
	ActorID     uint64
	ExpiresAt   time.Time
	InstalledAt *time.Time
	Generation  string
	Active      bool
	Enabled     bool
}

func (RepositoryVersion) TableName() string { return "skill_repository_versions" }

func (m *Model) RepositoryCatalog(ctx context.Context, project string) ([]RepositoryVersion, error) {
	return rls.InProjectScopeTx(ctx, m.db, project, func(tx *gorm.DB) ([]RepositoryVersion, error) {
		var rows []RepositoryVersion
		err := tx.Omit("records").Where("project_id = ? AND installed_at IS NOT NULL", project).Order("active DESC,installed_at DESC").Find(&rows).Error
		return rows, err
	})
}

func (m *Model) ActiveRepository(ctx context.Context, project, key string) (*RepositoryVersion, error) {
	return rls.InProjectScopeTx(ctx, m.db, project, func(tx *gorm.DB) (*RepositoryVersion, error) {
		var row RepositoryVersion
		err := tx.Where("project_id = ? AND skill_key = ? AND active", project, key).Take(&row).Error
		return &row, err
	})
}

func (m *Model) LockRepositoryTx(tx *gorm.DB, project, key string) (*RepositoryVersion, error) {
	var row RepositoryVersion
	res := tx.Omit("records").Clauses(clause.Locking{Strength: "UPDATE"}).Where("project_id = ? AND skill_key = ? AND active", project, key).Limit(1).Find(&row)
	return &row, res.Error
}
func (m *Model) LockVersionTx(tx *gorm.DB, project, key, id string) (*RepositoryVersion, error) {
	var row RepositoryVersion
	res := tx.Omit("records").Clauses(clause.Locking{Strength: "UPDATE"}).Where("project_id = ? AND skill_key = ? AND id = ?", project, key, id).Take(&row)
	return &row, res.Error
}

func (m *Model) DeletePreviewsTx(tx *gorm.DB, project string, actor uint64, now time.Time) error {
	return tx.Where("project_id = ? AND installed_at IS NULL AND (actor_id = ? OR expires_at <= ?)", project, actor, now).Delete(&RepositoryVersion{}).Error
}
func (m *Model) CreatePreviewTx(tx *gorm.DB, row *RepositoryVersion) error {
	return tx.Create(row).Error
}

func (m *Model) RetireVersionTx(tx *gorm.DB, project, id string) error {
	return tx.Model(&RepositoryVersion{}).Where("project_id = ? AND id = ? AND active", project, id).Updates(map[string]any{"active": false, "enabled": false}).Error
}
func (m *Model) ActivateVersionTx(tx *gorm.DB, row *RepositoryVersion) error {
	return tx.Model(&RepositoryVersion{}).Where("project_id = ? AND id = ?", row.ProjectID, row.ID).Updates(map[string]any{"active": true, "enabled": row.Enabled, "generation": row.Generation, "installed_at": row.InstalledAt}).Error
}
func (m *Model) ToggleRepositoryTx(tx *gorm.DB, project, key, generation string, enabled bool) (bool, error) {
	res := tx.Model(&RepositoryVersion{}).Where("project_id = ? AND skill_key = ? AND active", project, key).Updates(map[string]any{"enabled": enabled, "generation": generation})
	return res.RowsAffected == 1, res.Error
}
