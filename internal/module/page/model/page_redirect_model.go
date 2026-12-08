package pagemodel

import (
	"context"
	"errors"
	"time"

	"gorm.io/gorm"

	"go_wp/pkg/rls"
)

const tableNamePageRoutes = "page_routes"

const (
	RouteKindActive = "active"

	RouteKindRedirect = "redirect"
)

type PageRouteEntity struct {
	ProjectID      string    `gorm:"column:project_id;primaryKey"`
	Path           string    `gorm:"column:path;primaryKey"`
	PageID         *string   `gorm:"column:page_id"`
	PresentationID *string   `gorm:"column:presentation_id"`
	RouteKind      string    `gorm:"column:route_kind;not null"`
	ArtifactID     *string   `gorm:"column:artifact_id"`
	UpdatedAt      time.Time `gorm:"column:update_time;not null"`
	Enabled        bool      `gorm:"column:enabled;not null;default:true"`
	RedirectTarget string    `gorm:"column:redirect_target;not null;default:''"`
	RedirectStatus int       `gorm:"column:redirect_status;not null;default:301"`
}

func (PageRouteEntity) TableName() string { return tableNamePageRoutes }

func (m *Model) ListRedirectRoutes(ctx context.Context, projectID string) (list []PageRouteEntity, err error) {
	if projectID == "" {
		return nil, nil
	}
	err = rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
		return tx.Model(&PageRouteEntity{}).
			Where("project_id = ? AND route_kind = ?", projectID, RouteKindRedirect).
			Order("path ASC").Find(&list).Error
	})
	return list, err
}

func (m *Model) ListActiveRoutesByProject(ctx context.Context, projectID string) (list []PageRouteEntity, err error) {
	if projectID == "" {
		return nil, nil
	}
	err = rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
		return tx.Model(&PageRouteEntity{}).
			Where("project_id = ? AND route_kind = ?", projectID, RouteKindActive).
			Order("path ASC").Find(&list).Error
	})
	return list, err
}

func (m *Model) GetActiveRouteByPath(ctx context.Context, projectID, path string) (e *PageRouteEntity, err error) {
	e = &PageRouteEntity{}
	err = rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
		return tx.Model(&PageRouteEntity{}).
			Where("project_id = ? AND path = ? AND route_kind = ?", projectID, path, RouteKindActive).
			First(e).Error
	})
	if err != nil {
		return nil, err
	}
	return e, nil
}

func (m *Model) DeleteRedirectRoute(ctx context.Context, projectID, path string) (int64, error) {
	return rls.InProjectScopeTx(ctx, m.db, projectID, func(tx *gorm.DB) (int64, error) {
		res := tx.Model(&PageRouteEntity{}).
			Where("project_id = ? AND path = ? AND route_kind = ?", projectID, path, RouteKindRedirect).
			Delete(&PageRouteEntity{})
		return res.RowsAffected, res.Error
	})
}

func (m *Model) DeleteRedirectRouteTx(ctx context.Context, tx *gorm.DB, projectID, path string) (n int64, err error) {
	if tx == nil {
		return 0, errors.New("page: 删除重定向行必须在调用方事务内")
	}
	res := tx.WithContext(ctx).Model(&PageRouteEntity{}).
		Where("project_id = ? AND path = ? AND route_kind = ?", projectID, path, RouteKindRedirect).
		Delete(&PageRouteEntity{})
	if res.Error != nil {
		return 0, res.Error
	}
	return res.RowsAffected, nil
}

// GetRedirectRoute 读取指定工程下的一条重定向路由记录。
func (m *Model) GetRedirectRoute(ctx context.Context, projectID, path string) (*PageRouteEntity, error) {
	e := &PageRouteEntity{}
	err := rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
		return tx.Model(&PageRouteEntity{}).
			Where("project_id = ? AND path = ? AND route_kind = ?", projectID, path, RouteKindRedirect).
			First(e).Error
	})
	if err != nil {
		return nil, err
	}
	return e, nil
}

// UpsertRedirectRoute 在工程作用域内写入或更新重定向路由记录。
func (m *Model) UpsertRedirectRoute(ctx context.Context, row *PageRouteEntity) error {
	if row == nil {
		return errors.New("page: redirect row is nil")
	}
	return rls.InProjectScope(ctx, m.db, row.ProjectID, func(tx *gorm.DB) error {
		var existing PageRouteEntity
		err := tx.Model(&PageRouteEntity{}).
			Where("project_id = ? AND path = ? AND route_kind = ?", row.ProjectID, row.Path, RouteKindRedirect).
			First(&existing).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return tx.Create(row).Error
		}
		if err != nil {
			return err
		}
		return tx.Model(&PageRouteEntity{}).
			Where("project_id = ? AND path = ? AND route_kind = ?", row.ProjectID, row.Path, RouteKindRedirect).
			Updates(map[string]any{
				"page_id":         row.PageID,
				"presentation_id": row.PresentationID,
				"enabled":         row.Enabled,
				"redirect_target": row.RedirectTarget,
				"redirect_status": row.RedirectStatus,
				"update_time":     row.UpdatedAt,
			}).Error
	})
}

// UpdateRedirectRoute 在同一事务内更新重定向配置，支持修改源路径。
func (m *Model) UpdateRedirectRoute(ctx context.Context, projectID, oldPath string, row *PageRouteEntity) error {
	if row == nil {
		return errors.New("page: redirect row is nil")
	}
	return rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
		if oldPath == row.Path {
			res := tx.Model(&PageRouteEntity{}).
				Where("project_id = ? AND path = ? AND route_kind = ?", projectID, oldPath, RouteKindRedirect).
				Updates(map[string]any{
					"page_id":         row.PageID,
					"presentation_id": row.PresentationID,
					"enabled":         row.Enabled,
					"redirect_target": row.RedirectTarget,
					"redirect_status": row.RedirectStatus,
					"update_time":     row.UpdatedAt,
				})
			if res.Error != nil {
				return res.Error
			}
			if res.RowsAffected == 0 {
				return gorm.ErrRecordNotFound
			}
			return nil
		}
		del := tx.Model(&PageRouteEntity{}).
			Where("project_id = ? AND path = ? AND route_kind = ?", projectID, oldPath, RouteKindRedirect).
			Delete(&PageRouteEntity{})
		if del.Error != nil {
			return del.Error
		}
		if del.RowsAffected == 0 {
			return gorm.ErrRecordNotFound
		}
		return tx.Create(row).Error
	})
}

// SetRedirectEnabled 更新重定向的启用开关。
func (m *Model) SetRedirectEnabled(ctx context.Context, projectID, path string, enabled bool) (updated bool, err error) {
	err = rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
		res := tx.Model(&PageRouteEntity{}).
			Where("project_id = ? AND path = ? AND route_kind = ?", projectID, path, RouteKindRedirect).
			Updates(map[string]any{"enabled": enabled, "update_time": time.Now().UTC()})
		if res.Error != nil {
			return res.Error
		}
		updated = res.RowsAffected > 0
		return nil
	})
	return updated, err
}
