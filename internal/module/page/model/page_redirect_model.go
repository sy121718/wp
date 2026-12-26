package pagemodel

import (
	"context"
	"errors"
	"strings"
	"time"

	"gorm.io/gorm"

	"go_wp/pkg/rls"
)

var errSiteIDRequired = errors.New("page: site_id 不能为空")

const tableNamePageRoutes = "page_routes"

const (
	RouteKindActive = "active"

	RouteKindRedirect = "redirect"
)

type PageRouteEntity struct {
	ProjectID      string    `gorm:"column:project_id;not null"`
	SiteID         string    `gorm:"column:site_id;primaryKey"`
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

// GetActiveRouteByPathForSite 按站点维度 (site_id, path) 读取激活路由记录。
func (m *Model) GetActiveRouteByPathForSite(ctx context.Context, projectID, siteID, path string) (e *PageRouteEntity, err error) {
	siteID = strings.TrimSpace(siteID)
	if siteID == "" {
		return nil, errSiteIDRequired
	}
	e = &PageRouteEntity{}
	err = rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
		q := tx.Model(&PageRouteEntity{}).
			Where("project_id = ? AND path = ? AND route_kind = ?", projectID, path, RouteKindActive)
		q = q.Where("site_id = ?", siteID)
		return q.First(e).Error
	})
	if err != nil {
		return nil, err
	}
	return e, nil
}

// DeleteRedirectRouteForSite 按站点维度 (site_id, path) 删除重定向路由记录。
func (m *Model) DeleteRedirectRouteForSite(ctx context.Context, projectID, siteID, path string) (int64, error) {
	siteID = strings.TrimSpace(siteID)
	if siteID == "" {
		return 0, errSiteIDRequired
	}
	return rls.InProjectScopeTx(ctx, m.db, projectID, func(tx *gorm.DB) (int64, error) {
		q := tx.Model(&PageRouteEntity{}).
			Where("project_id = ? AND path = ? AND route_kind = ?", projectID, path, RouteKindRedirect)
		q = q.Where("site_id = ?", siteID)
		res := q.Delete(&PageRouteEntity{})
		return res.RowsAffected, res.Error
	})
}

// DeleteRedirectRouteForSiteTx 在调用方事务内按站点维度 (site_id, path) 删除重定向路由记录。
func (m *Model) DeleteRedirectRouteForSiteTx(ctx context.Context, tx *gorm.DB, projectID, siteID, path string) (n int64, err error) {
	siteID = strings.TrimSpace(siteID)
	if siteID == "" {
		return 0, errSiteIDRequired
	}
	if tx == nil {
		return 0, errors.New("page: 删除重定向行必须在调用方事务内")
	}
	q := tx.WithContext(ctx).Model(&PageRouteEntity{}).
		Where("project_id = ? AND path = ? AND route_kind = ?", projectID, path, RouteKindRedirect)
	q = q.Where("site_id = ?", siteID)
	res := q.Delete(&PageRouteEntity{})
	if res.Error != nil {
		return 0, res.Error
	}
	return res.RowsAffected, nil
}

// GetRedirectRouteForSite 按站点维度 (site_id, path) 读取重定向路由记录。
func (m *Model) GetRedirectRouteForSite(ctx context.Context, projectID, siteID, path string) (*PageRouteEntity, error) {
	siteID = strings.TrimSpace(siteID)
	if siteID == "" {
		return nil, errSiteIDRequired
	}
	e := &PageRouteEntity{}
	err := rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
		q := tx.Model(&PageRouteEntity{}).
			Where("project_id = ? AND path = ? AND route_kind = ?", projectID, path, RouteKindRedirect)
		q = q.Where("site_id = ?", siteID)
		return q.First(e).Error
	})
	if err != nil {
		return nil, err
	}
	return e, nil
}

// UpsertRedirectRoute 在工程作用域内写入或更新重定向路由记录；严格限定在目标站点。
func (m *Model) UpsertRedirectRoute(ctx context.Context, row *PageRouteEntity) error {
	if row == nil {
		return errors.New("page: redirect row is nil")
	}
	siteID := strings.TrimSpace(row.SiteID)
	if siteID == "" {
		return errSiteIDRequired
	}
	return rls.InProjectScope(ctx, m.db, row.ProjectID, func(tx *gorm.DB) error {
		scope := func() *gorm.DB {
			q := tx.Model(&PageRouteEntity{}).
				Where("project_id = ? AND path = ? AND route_kind = ?", row.ProjectID, row.Path, RouteKindRedirect)
			q = q.Where("site_id = ?", siteID)
			return q
		}
		var existing PageRouteEntity
		err := scope().First(&existing).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return tx.Create(row).Error
		}
		if err != nil {
			return err
		}
		return scope().Updates(map[string]any{
			"page_id":         row.PageID,
			"presentation_id": row.PresentationID,
			"enabled":         row.Enabled,
			"redirect_target": row.RedirectTarget,
			"redirect_status": row.RedirectStatus,
			"update_time":     row.UpdatedAt,
		}).Error
	})
}

// UpdateRedirectRouteForSite 在同一事务内按站点维度 (site_id, oldPath) 更新重定向配置，支持修改源路径。
func (m *Model) UpdateRedirectRouteForSite(ctx context.Context, projectID, siteID, oldPath string, row *PageRouteEntity) error {
	if row == nil {
		return errors.New("page: redirect row is nil")
	}
	siteID = strings.TrimSpace(siteID)
	if siteID == "" {
		return errSiteIDRequired
	}
	if rowSID := strings.TrimSpace(row.SiteID); rowSID != "" && rowSID != siteID {
		return errors.New("page: redirect row site_id 与参数不一致")
	}
	next := *row
	next.SiteID = siteID
	row = &next
	return rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
		scope := func() *gorm.DB {
			q := tx.Model(&PageRouteEntity{}).
				Where("project_id = ? AND path = ? AND route_kind = ?", projectID, oldPath, RouteKindRedirect)
			q = q.Where("site_id = ?", siteID)
			return q
		}
		if oldPath == row.Path {
			res := scope().Updates(map[string]any{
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
		del := scope().Delete(&PageRouteEntity{})
		if del.Error != nil {
			return del.Error
		}
		if del.RowsAffected == 0 {
			return gorm.ErrRecordNotFound
		}
		return tx.Create(row).Error
	})
}

// SetRedirectEnabledForSite 按站点维度 (site_id, path) 更新重定向的启用开关。
func (m *Model) SetRedirectEnabledForSite(ctx context.Context, projectID, siteID, path string, enabled bool) (updated bool, err error) {
	siteID = strings.TrimSpace(siteID)
	if siteID == "" {
		return false, errSiteIDRequired
	}
	err = rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
		q := tx.Model(&PageRouteEntity{}).
			Where("project_id = ? AND path = ? AND route_kind = ?", projectID, path, RouteKindRedirect)
		q = q.Where("site_id = ?", siteID)
		res := q.Updates(map[string]any{"enabled": enabled, "update_time": time.Now().UTC()})
		if res.Error != nil {
			return res.Error
		}
		updated = res.RowsAffected > 0
		return nil
	})
	return updated, err
}

// UpdateRedirectTargetForSite 按站点维度 (site_id, path) 仅更新重定向目标与状态码，保留归属关系与启用状态。
func (m *Model) UpdateRedirectTargetForSite(ctx context.Context, projectID, siteID, path, target string, statusCode int, at time.Time) (bool, error) {
	siteID = strings.TrimSpace(siteID)
	if siteID == "" {
		return false, errSiteIDRequired
	}
	var updated bool
	err := rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
		res := tx.Model(&PageRouteEntity{}).
			Where("project_id = ? AND site_id = ? AND path = ? AND route_kind = ?", projectID, siteID, path, RouteKindRedirect).
			Updates(map[string]any{
				"redirect_target": target,
				"redirect_status": statusCode,
				"update_time":     at,
			})
		if res.Error != nil {
			return res.Error
		}
		updated = res.RowsAffected > 0
		return nil
	})
	return updated, err
}
