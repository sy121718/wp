package pubservice

import (
	"context"

	"gorm.io/gorm"
)

// MovePageRouteTx 供页面改 URL 时在同一事务内迁移该页其它已发布语种的激活路由。
func (s *Service) MovePageRouteTx(ctx context.Context, tx *gorm.DB, projectID, oldPath, newPath, pageID string) error {
	return s.model.MoveActiveRoutePathTx(ctx, tx, projectID, oldPath, newPath, pageID)
}

// MovePageRouteForSiteTx 供页面改 URL 时按站点维度 (site_id, path) 迁移该页其它已发布语种的激活路由。
func (s *Service) MovePageRouteForSiteTx(ctx context.Context, tx *gorm.DB, projectID, siteID, oldPath, newPath, pageID string) error {
	return s.model.MoveActiveRoutePathForSiteTx(ctx, tx, projectID, siteID, oldPath, newPath, pageID)
}

// RetargetRedirectsTx 供页面改 URL 时同步更新 redirect_target。
func (s *Service) RetargetRedirectsTx(ctx context.Context, tx *gorm.DB, projectID string, moves map[string]string) error {
	return s.model.RetargetRedirectsTx(ctx, tx, projectID, moves)
}

// RetargetRedirectsForSiteTx 供页面改 URL 时按站点维度同步更新 redirect_target。
func (s *Service) RetargetRedirectsForSiteTx(ctx context.Context, tx *gorm.DB, projectID, siteID string, moves map[string]string) error {
	return s.model.RetargetRedirectsForSiteTx(ctx, tx, projectID, siteID, moves)
}
