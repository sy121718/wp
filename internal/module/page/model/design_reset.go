package pagemodel

import (
	"context"
	json "go_wp/pkg/jsonx"
	"go_wp/pkg/rls"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
	"time"
)

type DesignReset struct {
	ID         string `gorm:"primaryKey"`
	ProjectID  string
	ThemeID    string
	SiteID     *string
	Scope      string
	TargetName string
	Affected   int
	Snapshot   json.RawMessage
	CreatedAt  time.Time `gorm:"column:create_time"`
	RestoredAt *time.Time
}

func (DesignReset) TableName() string { return "page_design_resets" }

func (m *Model) ResetHistory(ctx context.Context, projectID, themeID string) (rows []DesignReset, err error) {
	err = rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
		return tx.Omit("snapshot").Where("project_id = ? AND theme_id = ?", projectID, themeID).Order("create_time DESC, id DESC").Limit(50).Find(&rows).Error
	})
	return
}
func (m *Model) LockResetTx(ctx context.Context, tx *gorm.DB, projectID, themeID, id string) (*DesignReset, error) {
	var record DesignReset
	err := tx.WithContext(ctx).Clauses(clause.Locking{Strength: "UPDATE"}).Where("project_id = ? AND theme_id = ? AND id = ?", projectID, themeID, id).Take(&record).Error
	return &record, err
}
func (m *Model) SaveResetTx(ctx context.Context, tx *gorm.DB, r *DesignReset) error {
	if r.RestoredAt == nil {
		return tx.WithContext(ctx).Create(r).Error
	}
	q := tx.WithContext(ctx).Model(&DesignReset{}).Where("project_id = ? AND theme_id = ? AND id = ? AND restored_at IS NULL", r.ProjectID, r.ThemeID, r.ID).Update("restored_at", *r.RestoredAt)
	if q.Error != nil {
		return q.Error
	}
	if q.RowsAffected != 1 {
		return ErrDraftVersionConflict
	}
	return nil
}
func (m *Model) LockSiteDesignTx(ctx context.Context, tx *gorm.DB, projectID, siteID string, ids []string) (rows []PageEntity, err error) {
	q := tx.WithContext(ctx).Clauses(clause.Locking{Strength: "UPDATE"}).Where("project_id = ? AND site_id = ? AND deleted_at IS NULL", projectID, siteID)
	if len(ids) > 0 {
		q = q.Where("id IN ?", ids)
	}
	err = q.Order("id ASC").Find(&rows).Error
	return
}
