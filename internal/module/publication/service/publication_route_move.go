package pubservice

import (
	"context"

	"gorm.io/gorm"
)

// MovePageRouteTx 供页面改 URL 时在同一事务内迁移该页其它已发布语种的激活路由。
func (s *Service) MovePageRouteTx(ctx context.Context, tx *gorm.DB, projectID, oldPath, newPath, pageID string) error {
	return s.model.MoveActiveRoutePathTx(ctx, tx, projectID, oldPath, newPath, pageID)
}

// RetargetRedirectsTx 供页面改 URL 时同步更新 redirect_target。
func (s *Service) RetargetRedirectsTx(ctx context.Context, tx *gorm.DB, projectID string, moves map[string]string) error {
	return s.model.RetargetRedirectsTx(ctx, tx, projectID, moves)
}
