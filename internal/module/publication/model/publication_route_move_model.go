package pubmodel

import (
	"context"
	"slices"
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
	cleaned := make(map[string]string, len(moves))
	oldPaths := make([]string, 0, len(moves))
	for oldPath, newPath := range moves {
		oldPath, newPath = strings.TrimSpace(oldPath), strings.TrimSpace(newPath)
		if oldPath == "" || newPath == "" || oldPath == newPath {
			continue
		}
		if _, exists := cleaned[oldPath]; !exists {
			oldPaths = append(oldPaths, oldPath)
		}
		cleaned[oldPath] = newPath
	}
	if len(oldPaths) == 0 {
		return nil
	}
	slices.Sort(oldPaths)

	// 单条 CASE 语句同时改写所有命中旧目标的行，避免链式或交换迁移时二次覆盖。
	var caseSQL strings.Builder
	caseSQL.WriteString("CASE redirect_target")
	args := make([]any, 0, len(oldPaths)*2)
	for _, oldPath := range oldPaths {
		caseSQL.WriteString(" WHEN ? THEN ?")
		args = append(args, oldPath, cleaned[oldPath])
	}
	caseSQL.WriteString(" ELSE redirect_target END")

	now := time.Now().UTC()
	q := tx.WithContext(ctx).Model(&RouteEntity{}).
		Where("project_id = ? AND route_kind = ? AND redirect_target IN ?", projectID, RouteRedirect, oldPaths)
	if siteID != "" {
		q = q.Where("site_id = ?", siteID)
	}
	return q.Updates(map[string]any{
		"redirect_target": gorm.Expr(caseSQL.String(), args...),
		"update_time":     now,
	}).Error
}
