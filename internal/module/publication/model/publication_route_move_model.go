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
	if tx == nil {
		return gorm.ErrInvalidTransaction
	}
	if err := rls.ScopeTx(tx, projectID); err != nil {
		return err
	}
	return tx.WithContext(ctx).Model(&RouteEntity{}).
		Where("project_id = ? AND path = ? AND page_id = ? AND route_kind = ?", projectID, oldPath, pageID, "active").
		Updates(map[string]any{"path": newPath, "update_time": time.Now().UTC()}).Error
}

// RetargetRedirectsTx 把 redirect_target 指向旧路径的重定向行改指新路径。
func (m *Model) RetargetRedirectsTx(ctx context.Context, tx *gorm.DB, projectID string, moves map[string]string) error {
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
		if err := tx.WithContext(ctx).Model(&RouteEntity{}).
			Where("project_id = ? AND route_kind = ? AND redirect_target = ?", projectID, "redirect", oldPath).
			Updates(map[string]any{"redirect_target": newPath, "update_time": now}).Error; err != nil {
			return err
		}
	}
	return nil
}
