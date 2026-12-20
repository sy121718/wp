package pubmodel

import (
	"context"
	"strings"
	"time"

	"gorm.io/gorm"

	"go_wp/pkg/rls"
)

// MoveActiveRoutePathTx 把某页面名下的激活路由迁到新路径。
func (m *Model) MoveActiveRoutePathTx(ctx context.Context, tx *gorm.DB, projectID, oldPath, newPath, pageID string) error {
	return m.moveActiveRoutePathTx(ctx, tx, projectID, "", oldPath, newPath, pageID)
}

// MoveActiveRoutePathForSiteTx 按站点维度 (site_id, path) 把某页面名下的激活路由迁到新路径。
func (m *Model) MoveActiveRoutePathForSiteTx(ctx context.Context, tx *gorm.DB, projectID, siteID, oldPath, newPath, pageID string) error {
	sid := strings.TrimSpace(siteID)
	if sid == "" {
		return errSiteIDRequired
	}
	return m.moveActiveRoutePathTx(ctx, tx, projectID, sid, oldPath, newPath, pageID)
}

func (m *Model) moveActiveRoutePathTx(ctx context.Context, tx *gorm.DB, projectID, siteID, oldPath, newPath, pageID string) error {
	if tx == nil {
		return gorm.ErrInvalidTransaction
	}
	if err := rls.ScopeTx(tx, projectID); err != nil {
		return err
	}
	q := tx.WithContext(ctx).Model(&RouteEntity{}).
		Where("project_id = ? AND path = ? AND page_id = ? AND route_kind = ?", projectID, oldPath, pageID, RouteActive)
	if siteID != "" {
		q = q.Where("site_id = ?", siteID)
	}
	return q.Updates(map[string]any{"path": newPath, "update_time": time.Now().UTC()}).Error
}

// RetargetRedirectsTx 把 redirect_target 指向旧路径的重定向行改指新路径。
func (m *Model) RetargetRedirectsTx(ctx context.Context, tx *gorm.DB, projectID string, moves map[string]string) error {
	return m.retargetRedirectsTx(ctx, tx, projectID, "", moves)
}

// RetargetRedirectsForSiteTx 按站点维度把 redirect_target 指向旧路径的重定向行改指新路径。
func (m *Model) RetargetRedirectsForSiteTx(ctx context.Context, tx *gorm.DB, projectID, siteID string, moves map[string]string) error {
	if tx == nil || len(moves) == 0 {
		return nil
	}
	sid := strings.TrimSpace(siteID)
	if sid == "" {
		return errSiteIDRequired
	}
	return m.retargetRedirectsTx(ctx, tx, projectID, sid, moves)
}

func (m *Model) retargetRedirectsTx(ctx context.Context, tx *gorm.DB, projectID, siteID string, moves map[string]string) error {
	if tx == nil || len(moves) == 0 {
		return nil
	}
	if err := rls.ScopeTx(tx, projectID); err != nil {
		return err
	}
	now := time.Now().UTC()
	for oldPath, newPath := range moves {
		oldPath, newPath = strings.TrimSpace(oldPath), strings.TrimSpace(newPath)
		if oldPath == "" || newPath == "" || oldPath == newPath {
			continue
		}
		q := tx.WithContext(ctx).Model(&RouteEntity{}).
			Where("project_id = ? AND route_kind = ? AND redirect_target = ?", projectID, RouteRedirect, oldPath)
		if siteID != "" {
			q = q.Where("site_id = ?", siteID)
		}
		if err := q.Updates(map[string]any{"redirect_target": newPath, "update_time": now}).Error; err != nil {
			return err
		}
	}
	return nil
}
