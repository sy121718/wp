package adminmodel

import (
	"context"

	"gorm.io/gorm"
)

// PermissionEntity 只投影可授予的内部资源，用于校验敏感操作和令牌范围。
type PermissionEntity struct {
	PermissionCode string
	PermissionName string `gorm:"column:title"`
	APIPath        string `gorm:"column:api_path"`
	APIMethod      string `gorm:"column:api_method"`
	Status         int
}

func (m *MenuModel) permissions(ctx context.Context) *gorm.DB {
	return m.DB(ctx).Select("permission_code, title, api_path, api_method, status").Where("deleted_at IS NULL AND type = ? AND permission_code IS NOT NULL", MenuTypeMenu)
}

func (m *MenuModel) EnabledPermissions(ctx context.Context) ([]PermissionEntity, error) {
	var rows []PermissionEntity
	err := m.permissions(ctx).Where("status = ?", MenuStatusEnabled).Order("id ASC").Find(&rows).Error
	return rows, err
}

func (m *MenuModel) ExistsEnabledCode(ctx context.Context, code string) (bool, error) {
	var count int64
	err := m.permissions(ctx).Where("permission_code = ? AND status = ?", code, MenuStatusEnabled).Count(&count).Error
	return count > 0, err
}
