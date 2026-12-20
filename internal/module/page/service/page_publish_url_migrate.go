package pageservice

import (
	"context"
	"fmt"
	"strings"

	"gorm.io/gorm"
)

// migratePublishedLangPathsTx 在改逻辑路径时同步迁移该页其它已发布语种的激活路径与路由，
// 并把指向旧路径的 redirect_target 一并改指新路径。
func (s *Service) migratePublishedLangPathsTx(ctx context.Context, tx *gorm.DB, in updateURLApplyInput) error {
	if in.Page == nil || strings.TrimSpace(in.OldLogicalPath) == "" || strings.TrimSpace(in.NewLogicalPath) == "" {
		return nil
	}
	langs := in.RouteLangs
	if len(langs) == 0 {
		langs = []string{in.Lang}
	}
	newEntries, err := s.siteRouteEntriesForLangs(ctx, in.Page.ProjectID, in.NewLogicalPath, langs)
	if err != nil {
		return ErrInvalidPath
	}
	newByLang := make(map[string]string, len(newEntries))
	for _, e := range newEntries {
		newByLang[e.Lang] = e.Path
	}
	pubs, err := s.model.ListPublicationsByPageTx(ctx, tx, in.Page.ProjectID, in.Page.ID)
	if err != nil {
		return err
	}
	moves := map[string]string{}
	siteID := strings.TrimSpace(in.Page.SiteID)
	for _, pub := range pubs {
		if strings.EqualFold(pub.Lang, in.Lang) {
			continue
		}
		newPath := strings.TrimSpace(newByLang[pub.Lang])
		oldPath := strings.TrimSpace(pub.ActivePath)
		if newPath == "" || oldPath == "" || newPath == oldPath {
			continue
		}
		if merr := s.model.MovePublishedLangPathTx(ctx, tx, in.Page.ProjectID, in.Page.ID, pub.Lang, newPath); merr != nil {
			return merr
		}
		moves[oldPath] = newPath
		if siteID != "" {
			if mv, ok := s.routes.(interface {
				MovePageRouteForSiteTx(ctx context.Context, tx *gorm.DB, projectID, siteID, oldPath, newPath, pageID string) error
			}); ok && mv != nil {
				if rerr := mv.MovePageRouteForSiteTx(ctx, tx, in.Page.ProjectID, siteID, oldPath, newPath, in.Page.ID); rerr != nil {
					return fmt.Errorf("迁移语种 %s 路由失败: %w", pub.Lang, rerr)
				}
				continue
			}
		}
		if mv, ok := s.routes.(interface {
			MovePageRouteTx(ctx context.Context, tx *gorm.DB, projectID, oldPath, newPath, pageID string) error
		}); ok && mv != nil {
			if rerr := mv.MovePageRouteTx(ctx, tx, in.Page.ProjectID, oldPath, newPath, in.Page.ID); rerr != nil {
				return fmt.Errorf("迁移语种 %s 路由失败: %w", pub.Lang, rerr)
			}
		}
	}
	if len(moves) > 0 {
		if siteID != "" {
			if rt, ok := s.routes.(interface {
				RetargetRedirectsForSiteTx(ctx context.Context, tx *gorm.DB, projectID, siteID string, moves map[string]string) error
			}); ok && rt != nil {
				if rerr := rt.RetargetRedirectsForSiteTx(ctx, tx, in.Page.ProjectID, siteID, moves); rerr != nil {
					return rerr
				}
				return nil
			}
		}
		if rt, ok := s.routes.(interface {
			RetargetRedirectsTx(ctx context.Context, tx *gorm.DB, projectID string, moves map[string]string) error
		}); ok && rt != nil {
			if rerr := rt.RetargetRedirectsTx(ctx, tx, in.Page.ProjectID, moves); rerr != nil {
				return rerr
			}
		}
	}
	return nil
}
