package adminmodel

import (
	"context"
	"gorm.io/gorm"
	"strings"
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

func (m *MenuModel) ListByCodes(ctx context.Context, codes []string) ([]PermissionEntity, error) {
	if len(codes) == 0 {
		return nil, nil
	}
	var list []PermissionEntity
	err := m.permissions(ctx).Where("permission_code IN ?", codes).Order("id ASC").Find(&list).Error
	return list, err
}

// ListByPathMethod 返回 api_path/api_method 命中的目录行（含被停用的）。
//
// 页面与后台写入口复用别的操作权限时不带自己的 Perm，核对它们只能按
// 「实际检查的 AuthObject/AuthMethod」去目录里找对应策略行。
func (m *MenuModel) ListByPathMethod(ctx context.Context, path, method string) ([]PermissionEntity, error) {
	var list []PermissionEntity
	err := m.permissions(ctx).Where("api_path = ? AND upper(api_method) = ?", path, strings.ToUpper(method)).
		Order("id ASC").Find(&list).Error
	return list, err
}

func (m *MenuModel) ExistsEnabledCode(ctx context.Context, code string) (bool, error) {
	var count int64
	err := m.permissions(ctx).Where("permission_code = ? AND status = ?", code, MenuStatusEnabled).Count(&count).Error
	return count > 0, err
}
