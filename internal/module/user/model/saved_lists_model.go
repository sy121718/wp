package model

import (
	"context"
	"time"

	"go_wp/pkg/rls"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type SavedList struct {
	ProjectID, SiteID, OwnerKey string
	Contents                    []byte
	ExpiresAt                   *time.Time
	UpdateTime                  time.Time
}

func (SavedList) TableName() string { return "user_saved_lists" }

func (m *UserModel) GetSaved(ctx context.Context, pid, site, key string) (*SavedList, error) {
	return rls.InProjectScopeTx(ctx, m.db, pid, func(tx *gorm.DB) (*SavedList, error) { return findSaved(tx, pid, site, key) })
}
func findSaved(tx *gorm.DB, pid, site, key string) (*SavedList, error) {
	var row SavedList
	q := tx.Where("project_id=? AND site_id=? AND owner_key=?", pid, site, key).Limit(1).Find(&row)
	if q.Error != nil || q.RowsAffected == 0 {
		return nil, q.Error
	}
	return &row, nil
}

func (m *UserModel) LockSavedTx(ctx context.Context, tx *gorm.DB, pid, site, key string, create bool) (*SavedList, error) {
	tx = tx.WithContext(ctx)
	if create {
		seed := SavedList{ProjectID: pid, SiteID: site, OwnerKey: key, Contents: []byte("{}"), UpdateTime: time.Now().UTC()}
		if err := tx.Clauses(clause.OnConflict{DoNothing: true}).Create(&seed).Error; err != nil {
			return nil, err
		}
	}
	return findSaved(tx.Clauses(clause.Locking{Strength: "UPDATE"}), pid, site, key)
}
func (m *UserModel) ReplaceSavedTx(ctx context.Context, tx *gorm.DB, row *SavedList) error {
	return tx.WithContext(ctx).Model(&SavedList{}).Where("project_id=? AND site_id=? AND owner_key=?", row.ProjectID, row.SiteID, row.OwnerKey).Select("contents", "update_time", "expires_at").Updates(row).Error
}
func (m *UserModel) DeleteSavedTx(ctx context.Context, tx *gorm.DB, row *SavedList) error {
	return tx.WithContext(ctx).Where("project_id=? AND site_id=? AND owner_key=?", row.ProjectID, row.SiteID, row.OwnerKey).Delete(&SavedList{}).Error
}
func (m *UserModel) PruneSavedTx(ctx context.Context, tx *gorm.DB, pid, site string, now time.Time) error {
	q := tx.WithContext(ctx).Model(&SavedList{}).Select("owner_key").Where("project_id=? AND site_id=? AND expires_at<=?", pid, site, now).Clauses(clause.Locking{Strength: "UPDATE", Options: "SKIP LOCKED"}).Order("expires_at").Limit(20)
	return tx.WithContext(ctx).Where("project_id=? AND site_id=? AND owner_key IN (?)", pid, site, q).Delete(&SavedList{}).Error
}
