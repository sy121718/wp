package projectmodel

import (
	"context"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	json "go_wp/pkg/jsonx"
	"go_wp/pkg/rls"
)

// LockThemeTx 在工程作用域内锁定主题行并核对存在。
func (m *Model) LockThemeTx(ctx context.Context, tx *gorm.DB, projectID, themeID string) (*ThemeEntity, error) {
	if err := rls.ScopeTx(tx, projectID); err != nil {
		return nil, err
	}
	var row ThemeEntity
	if err := tx.WithContext(ctx).Clauses(clause.Locking{Strength: "UPDATE"}).
		Where("id = ? AND project_id = ?", themeID, projectID).Take(&row).Error; err != nil {
		return nil, err
	}
	return &row, nil
}

// UpdateThemeTx 在调用方事务内更新主题名称与设置。
func (m *Model) UpdateThemeTx(ctx context.Context, tx *gorm.DB, projectID, id, name string, settings json.RawMessage, at time.Time) error {
	if err := rls.ScopeTx(tx, projectID); err != nil {
		return err
	}
	res := tx.WithContext(ctx).Model(&ThemeEntity{}).Where("id = ? AND project_id = ?", id, projectID).
		Updates(map[string]any{"name": name, "settings": settings, "update_time": at})
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected != 1 {
		return gorm.ErrRecordNotFound
	}
	return nil
}
