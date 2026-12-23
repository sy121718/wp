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

func (m *Model) GetActiveRouteByPath(ctx context.Context, projectID, path string) (e *PageRouteEntity, err error) {
	return m.getActiveRouteByPath(ctx, projectID, "", path)
}

// GetActiveRouteByPathForSite 按站点维度 (site_id, path) 读取激活路由记录。
func (m *Model) GetActiveRouteByPathForSite(ctx context.Context, projectID, siteID, path string) (e *PageRouteEntity, err error) {
	sid := strings.TrimSpace(siteID)
	if sid == "" {
		return nil, errSiteIDRequired
	}
	return m.getActiveRouteByPath(ctx, projectID, sid, path)
}

func (m *Model) getActiveRouteByPath(ctx context.Context, projectID, siteID, path string) (e *PageRouteEntity, err error) {
	e = &PageRouteEntity{}
	err = rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
		q := tx.Model(&PageRouteEntity{}).
			Where("project_id = ? AND path = ? AND route_kind = ?", projectID, path, RouteKindActive)
		if siteID != "" {
			q = q.Where("site_id = ?", siteID)
		}
		return q.First(e).Error
	})
	if err != nil {
		return nil, err
	}
	return e, nil
}

func (m *Model) DeleteRedirectRoute(ctx context.Context, projectID, path string) (int64, error) {
	return m.deleteRedirectRoute(ctx, projectID, "", path)
}

// DeleteRedirectRouteForSite 按站点维度 (site_id, path) 删除重定向路由记录。
func (m *Model) DeleteRedirectRouteForSite(ctx context.Context, projectID, siteID, path string) (int64, error) {
	sid := strings.TrimSpace(siteID)
	if sid == "" {
		return 0, errSiteIDRequired
	}
	return m.deleteRedirectRoute(ctx, projectID, sid, path)
}

func (m *Model) deleteRedirectRoute(ctx context.Context, projectID, siteID, path string) (int64, error) {
	return rls.InProjectScopeTx(ctx, m.db, projectID, func(tx *gorm.DB) (int64, error) {
		q := tx.Model(&PageRouteEntity{}).
			Where("project_id = ? AND path = ? AND route_kind = ?", projectID, path, RouteKindRedirect)
		if siteID != "" {
			q = q.Where("site_id = ?", siteID)
		}
		res := q.Delete(&PageRouteEntity{})
		return res.RowsAffected, res.Error
	})
}

func (m *Model) DeleteRedirectRouteTx(ctx context.Context, tx *gorm.DB, projectID, path string) (n int64, err error) {
	return m.deleteRedirectRouteTx(ctx, tx, projectID, "", path)
}

// DeleteRedirectRouteForSiteTx 在调用方事务内按站点维度 (site_id, path) 删除重定向路由记录。
func (m *Model) DeleteRedirectRouteForSiteTx(ctx context.Context, tx *gorm.DB, projectID, siteID, path string) (n int64, err error) {
	sid := strings.TrimSpace(siteID)
	if sid == "" {
		return 0, errSiteIDRequired
	}
	return m.deleteRedirectRouteTx(ctx, tx, projectID, sid, path)
}

func (m *Model) deleteRedirectRouteTx(ctx context.Context, tx *gorm.DB, projectID, siteID, path string) (n int64, err error) {
	if tx == nil {
		return 0, errors.New("page: 删除重定向行必须在调用方事务内")
	}
	q := tx.WithContext(ctx).Model(&PageRouteEntity{}).
		Where("project_id = ? AND path = ? AND route_kind = ?", projectID, path, RouteKindRedirect)
	if siteID != "" {
		q = q.Where("site_id = ?", siteID)
	}
	res := q.Delete(&PageRouteEntity{})
	if res.Error != nil {
		return 0, res.Error
	}
	return res.RowsAffected, nil
}

// GetRedirectRoute 读取指定工程下的一条重定向路由记录。
func (m *Model) GetRedirectRoute(ctx context.Context, projectID, path string) (*PageRouteEntity, error) {
	return m.getRedirectRoute(ctx, projectID, "", path)
}

// GetRedirectRouteForSite 按站点维度 (site_id, path) 读取重定向路由记录。
func (m *Model) GetRedirectRouteForSite(ctx context.Context, projectID, siteID, path string) (*PageRouteEntity, error) {
	sid := strings.TrimSpace(siteID)
	if sid == "" {
		return nil, errSiteIDRequired
	}
	return m.getRedirectRoute(ctx, projectID, sid, path)
}

func (m *Model) getRedirectRoute(ctx context.Context, projectID, siteID, path string) (*PageRouteEntity, error) {
	e := &PageRouteEntity{}
	err := rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
		q := tx.Model(&PageRouteEntity{}).
			Where("project_id = ? AND path = ? AND route_kind = ?", projectID, path, RouteKindRedirect)
		if siteID != "" {
			q = q.Where("site_id = ?", siteID)
		}
		return q.First(e).Error
	})
	if err != nil {
		return nil, err
	}
	return e, nil
}

// UpsertRedirectRoute 在工程作用域内写入或更新重定向路由记录；当 row.SiteID 非空时严格追加 site_id 过滤。
func (m *Model) UpsertRedirectRoute(ctx context.Context, row *PageRouteEntity) error {
	if row == nil {
		return errors.New("page: redirect row is nil")
	}
	sid := strings.TrimSpace(row.SiteID)
	return rls.InProjectScope(ctx, m.db, row.ProjectID, func(tx *gorm.DB) error {
		scope := func() *gorm.DB {
			q := tx.Model(&PageRouteEntity{}).
				Where("project_id = ? AND path = ? AND route_kind = ?", row.ProjectID, row.Path, RouteKindRedirect)
			if sid != "" {
				q = q.Where("site_id = ?", sid)
			}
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

// UpdateRedirectRoute 在同一事务内更新重定向配置，支持修改源路径；当 row.SiteID 非空时严格追加 site_id 过滤。
func (m *Model) UpdateRedirectRoute(ctx context.Context, projectID, oldPath string, row *PageRouteEntity) error {
	if row == nil {
		return errors.New("page: redirect row is nil")
	}
	return m.updateRedirectRoute(ctx, projectID, strings.TrimSpace(row.SiteID), oldPath, row)
}

// UpdateRedirectRouteForSite 在同一事务内按站点维度 (site_id, oldPath) 更新重定向配置，支持修改源路径。
func (m *Model) UpdateRedirectRouteForSite(ctx context.Context, projectID, siteID, oldPath string, row *PageRouteEntity) error {
	if row == nil {
		return errors.New("page: redirect row is nil")
	}
	sid := strings.TrimSpace(siteID)
	if sid == "" {
		return errSiteIDRequired
	}
	if rowSID := strings.TrimSpace(row.SiteID); rowSID != "" && rowSID != sid {
		return errors.New("page: redirect row site_id 与参数不一致")
	}
	next := *row
	next.SiteID = sid
	return m.updateRedirectRoute(ctx, projectID, sid, oldPath, &next)
}

func (m *Model) updateRedirectRoute(ctx context.Context, projectID, siteID, oldPath string, row *PageRouteEntity) error {
	return rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
		scope := func() *gorm.DB {
			q := tx.Model(&PageRouteEntity{}).
				Where("project_id = ? AND path = ? AND route_kind = ?", projectID, oldPath, RouteKindRedirect)
			if siteID != "" {
				q = q.Where("site_id = ?", siteID)
			}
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

// SetRedirectEnabled 更新重定向的启用开关。
func (m *Model) SetRedirectEnabled(ctx context.Context, projectID, path string, enabled bool) (updated bool, err error) {
	return m.setRedirectEnabled(ctx, projectID, "", path, enabled)
}

// SetRedirectEnabledForSite 按站点维度 (site_id, path) 更新重定向的启用开关。
func (m *Model) SetRedirectEnabledForSite(ctx context.Context, projectID, siteID, path string, enabled bool) (updated bool, err error) {
	sid := strings.TrimSpace(siteID)
	if sid == "" {
		return false, errSiteIDRequired
	}
	return m.setRedirectEnabled(ctx, projectID, sid, path, enabled)
}

func (m *Model) setRedirectEnabled(ctx context.Context, projectID, siteID, path string, enabled bool) (updated bool, err error) {
	err = rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
		q := tx.Model(&PageRouteEntity{}).
			Where("project_id = ? AND path = ? AND route_kind = ?", projectID, path, RouteKindRedirect)
		if siteID != "" {
			q = q.Where("site_id = ?", siteID)
		}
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
	sid := strings.TrimSpace(siteID)
	if sid == "" {
		return false, errSiteIDRequired
	}
	var updated bool
	err := rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
		res := tx.Model(&PageRouteEntity{}).
			Where("project_id = ? AND site_id = ? AND path = ? AND route_kind = ?", projectID, sid, path, RouteKindRedirect).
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
