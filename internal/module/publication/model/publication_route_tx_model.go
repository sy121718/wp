package pubmodel

import (
	"context"
	"errors"
	"strings"
	"time"

	pubenums "go_wp/internal/module/publication/enums"
	"go_wp/pkg/rls"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

var ErrRouteOccupied = errors.New("publication: 目标路径已被其他实体占用")

func markRouteOccupiedErr(err error) error {
	if err == nil {
		return nil
	}
	if errors.Is(err, gorm.ErrDuplicatedKey) || strings.Contains(err.Error(), "23505") {
		return ErrRouteOccupied
	}
	return err
}

func (m *Model) MarkReceiptStateTx(ctx context.Context, tx *gorm.DB, id int64, state string, now time.Time) error {
	return tx.WithContext(ctx).Model(&ReceiptEntity{}).
		Where("id = ?", id).
		Updates(map[string]any{"receipt_state": state, "completed_at": now}).Error
}

func (m *Model) ListRedirectPathsByOwnerTx(ctx context.Context, tx *gorm.DB, projectID, pageID, presentationID string) ([]string, error) {
	q := tx.WithContext(ctx).Model(&RouteEntity{}).
		Where("project_id = ? AND route_kind = ?", projectID, RouteRedirect)
	if presentationID != "" {
		q = q.Where("presentation_id = ?", presentationID)
	} else {
		q = q.Where("page_id = ?", pageID)
	}
	var paths []string
	if err := q.Order("path ASC").Pluck("path", &paths).Error; err != nil {
		return nil, err
	}
	return paths, nil
}

func (m *Model) CreateReceiptTx(ctx context.Context, tx *gorm.DB, r *ReceiptEntity) error {
	if err := requireRealTx(tx); err != nil {
		return err
	}
	return tx.WithContext(ctx).Create(r).Error
}

func (m *Model) RenameReservedTx(ctx context.Context, tx *gorm.DB, projectID, pageID, oldPath, newPath string, onlyReserved bool, now time.Time) error {
	return m.renameReservedTx(ctx, tx, projectID, "", pageID, oldPath, newPath, onlyReserved, now)
}

// RenameReservedForSiteTx 按站点维度 (site_id, path) 重命名预占路由，避免同工程多站点同路径误命中。
func (m *Model) RenameReservedForSiteTx(ctx context.Context, tx *gorm.DB, projectID, siteID, pageID, oldPath, newPath string, onlyReserved bool, now time.Time) error {
	sid := strings.TrimSpace(siteID)
	if sid == "" {
		return errSiteIDRequired
	}
	return m.renameReservedTx(ctx, tx, projectID, sid, pageID, oldPath, newPath, onlyReserved, now)
}

func (m *Model) renameReservedTx(ctx context.Context, tx *gorm.DB, projectID, siteID, pageID, oldPath, newPath string, onlyReserved bool, now time.Time) error {
	var existing RouteEntity
	lookup := tx.WithContext(ctx).Where("project_id = ? AND path = ?", projectID, oldPath)
	if siteID != "" {
		lookup = lookup.Where("site_id = ?", siteID)
	}
	switch ferr := lookup.First(&existing).Error; {
	case errors.Is(ferr, gorm.ErrRecordNotFound):
		return nil
	case ferr != nil:
		return ferr
	}
	if existing.RouteKind != RouteReserved {

		if onlyReserved {
			return nil
		}
		if existing.PageID == nil || *existing.PageID != pageID {
			return pubenums.Err(pubenums.ErrRouteActiveRename)
		}
	}

	del := tx.WithContext(ctx).Where("project_id = ? AND path = ? AND page_id = ? AND route_kind = ?",
		projectID, newPath, pageID, RouteActive)
	if siteID != "" {
		del = del.Where("site_id = ?", siteID)
	}
	if err := del.Delete(&RouteEntity{}).Error; err != nil {
		return err
	}
	upd := tx.WithContext(ctx).Model(&RouteEntity{}).
		Where("project_id = ? AND path = ? AND page_id = ?", projectID, oldPath, pageID)
	if siteID != "" {
		upd = upd.Where("site_id = ?", siteID)
	}
	result := upd.Updates(map[string]any{"path": newPath, "update_time": now})
	if result.Error != nil {

		return markRouteOccupiedErr(result.Error)
	}
	if result.RowsAffected != 1 {

		return nil
	}
	return nil
}

func (m *Model) RedirectInTx(ctx context.Context, tx *gorm.DB, projectID, oldPath, pageID, presentationID string, toArtifact *string, now time.Time) error {
	return m.redirectInTx(ctx, tx, projectID, "", oldPath, pageID, presentationID, toArtifact, now)
}

// RedirectForSiteTx 按站点维度 (site_id, path) 将路由转为重定向；行不存在时携带 SiteID 插入，避免触发 NOT NULL 约束。
func (m *Model) RedirectForSiteTx(ctx context.Context, tx *gorm.DB, projectID, siteID, oldPath, pageID, presentationID string, toArtifact *string, now time.Time) error {
	sid := strings.TrimSpace(siteID)
	if sid == "" {
		return errSiteIDRequired
	}
	return m.redirectInTx(ctx, tx, projectID, sid, oldPath, pageID, presentationID, toArtifact, now)
}

func (m *Model) redirectInTx(ctx context.Context, tx *gorm.DB, projectID, siteID, oldPath, pageID, presentationID string, toArtifact *string, now time.Time) error {
	scope := func() *gorm.DB {
		q := tx.WithContext(ctx).Model(&RouteEntity{}).
			Where("project_id = ? AND path = ?", projectID, oldPath)
		if siteID != "" {
			q = q.Where("site_id = ?", siteID)
		}
		if presentationID != "" {
			q = q.Where("presentation_id = ?", presentationID)
		} else {
			q = q.Where("page_id = ?", pageID)
		}
		return q
	}
	result := scope().Updates(map[string]any{
		"route_kind":  RouteRedirect,
		"update_time": now,
	})
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected == 0 {

		ins := &RouteEntity{
			ProjectID: projectID, SiteID: siteID, Path: oldPath,
			PageID: nil, PresentationID: nil,
			RouteKind: RouteRedirect, UpdatedAt: now,
		}
		if pageID != "" {
			ins.PageID = &pageID
		}
		if presentationID != "" {
			ins.PresentationID = &presentationID
		}
		if cerr := tx.WithContext(ctx).Create(ins).Error; cerr != nil {

			return markRouteOccupiedErr(cerr)
		}
	}
	if toArtifact != nil {
		if uerr := scope().Update("artifact_id", *toArtifact).Error; uerr != nil {
			return uerr
		}
	}
	return nil
}

const ownershipExprSQL = "page_routes.page_id IS NOT DISTINCT FROM EXCLUDED.page_id" +
	" AND page_routes.presentation_id IS NOT DISTINCT FROM EXCLUDED.presentation_id"

// ActivateRouteForSiteTx 按站点维度 (site_id, path) 激活路由，允许同工程不同站点发布相同路径互不冲突。
func (m *Model) ActivateRouteForSiteTx(ctx context.Context, tx *gorm.DB, projectID, siteID, path string, pageID, presentationID *string, artifactID string, now time.Time) error {
	result := tx.WithContext(ctx).Clauses(clause.OnConflict{
		Columns:   []clause.Column{{Name: "site_id"}, {Name: "path"}},
		Where:     clause.Where{Exprs: []clause.Expression{clause.Expr{SQL: ownershipExprSQL}}},
		DoUpdates: clause.AssignmentColumns([]string{"route_kind", "artifact_id", "update_time"}),
	}).Create(&RouteEntity{
		ProjectID: projectID, SiteID: siteID, Path: path,
		PageID: pageID, PresentationID: presentationID,
		RouteKind: RouteActive, ArtifactID: &artifactID, UpdatedAt: now,
	})
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected == 0 {
		return ErrRouteOccupied
	}
	return nil
}

// ReservePathForSiteTx 按站点维度预占路径，同工程不同站点可预占相同路径。
func (m *Model) ReservePathForSiteTx(ctx context.Context, tx *gorm.DB, projectID, siteID, path, pageID string, now time.Time) error {
	pageIDCopy := pageID
	if cerr := tx.WithContext(ctx).Create(&RouteEntity{
		ProjectID: projectID, SiteID: siteID, Path: path, PageID: &pageIDCopy,
		RouteKind: RouteReserved, UpdatedAt: now,
	}).Error; cerr != nil {
		return markRouteOccupiedErr(cerr)
	}
	return nil
}

func (m *Model) ActivateRouteTx(ctx context.Context, tx *gorm.DB, projectID, path string, pageID, presentationID *string, artifactID string, now time.Time) error {
	result := tx.WithContext(ctx).Clauses(clause.OnConflict{
		Columns: []clause.Column{{Name: "site_id"}, {Name: "path"}},

		Where:     clause.Where{Exprs: []clause.Expression{clause.Expr{SQL: ownershipExprSQL}}},
		DoUpdates: clause.AssignmentColumns([]string{"route_kind", "artifact_id", "update_time"}),
	}).Create(&RouteEntity{
		ProjectID: projectID, Path: path,
		PageID: pageID, PresentationID: presentationID,
		RouteKind: RouteActive, ArtifactID: &artifactID, UpdatedAt: now,
	})
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected == 0 {

		return ErrRouteOccupied
	}
	return nil
}

func (m *Model) ReservePathTx(ctx context.Context, tx *gorm.DB, projectID, path, pageID string, now time.Time) error {
	pageIDCopy := pageID
	if cerr := tx.WithContext(ctx).Create(&RouteEntity{
		ProjectID: projectID, Path: path, PageID: &pageIDCopy,
		RouteKind: RouteReserved, UpdatedAt: now,
	}).Error; cerr != nil {
		return markRouteOccupiedErr(cerr)
	}
	return nil
}

// ReservePathsTx 在调用方事务内一次性为页面占坑多条路径（消掉每语言一条 INSERT N+1）。
func (m *Model) ReservePathsTx(ctx context.Context, tx *gorm.DB, projectID, siteID, pageID string, paths []string, now time.Time) error {
	if len(paths) == 0 {
		return nil
	}
	rows := make([]*RouteEntity, 0, len(paths))
	for _, p := range paths {
		pageIDCopy := pageID
		rows = append(rows, &RouteEntity{
			ProjectID: projectID,
			SiteID:    siteID,
			Path:      p,
			PageID:    &pageIDCopy,
			RouteKind: RouteReserved,
			UpdatedAt: now,
		})
	}
	if cerr := tx.WithContext(ctx).Create(&rows).Error; cerr != nil {
		return markRouteOccupiedErr(cerr)
	}
	return nil
}

func (m *Model) deleteRoutesByPageScope(db *gorm.DB, projectID, pageID string) *gorm.DB {
	return db.Where("project_id = ? AND page_id = ?", projectID, pageID)
}

func (m *Model) DeleteRoutesByPageTx(ctx context.Context, tx *gorm.DB, projectID, pageID string) error {
	return m.deleteRoutesByPageScope(tx.WithContext(ctx), projectID, pageID).Delete(&RouteEntity{}).Error
}

func (m *Model) DeleteRoutesByPage(ctx context.Context, projectID, pageID string) error {
	return rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
		return m.deleteRoutesByPageScope(tx.WithContext(ctx), projectID, pageID).Delete(&RouteEntity{}).Error
	})
}

func (m *Model) deleteRoutesByPresentationScope(db *gorm.DB, projectID, presentationID string) *gorm.DB {
	return db.Where("project_id = ? AND presentation_id = ?", projectID, presentationID)
}

func (m *Model) DeleteRoutesByPresentationTx(ctx context.Context, tx *gorm.DB, projectID, presentationID string) error {
	return m.deleteRoutesByPresentationScope(tx.WithContext(ctx), projectID, presentationID).
		Delete(&RouteEntity{}).Error
}

func (m *Model) deactivateRouteScope(db *gorm.DB, projectID, siteID, path, pageID, presentationID string) *gorm.DB {
	q := db.Where("project_id = ? AND path = ? AND route_kind = ?", projectID, path, RouteActive)
	if siteID != "" {
		q = q.Where("site_id = ?", siteID)
	}
	switch {
	case strings.TrimSpace(presentationID) != "":
		q = q.Where("presentation_id = ?", strings.TrimSpace(presentationID))
	case strings.TrimSpace(pageID) != "":
		q = q.Where("page_id = ?", strings.TrimSpace(pageID))
	default:
		q = q.Where("page_id IS NOT NULL")
	}
	return q
}

func (m *Model) DeactivateRouteTx(ctx context.Context, tx *gorm.DB, projectID, path, pageID, presentationID string) error {
	return m.deactivateRouteScope(tx.WithContext(ctx), projectID, "", path, pageID, presentationID).
		Delete(&RouteEntity{}).Error
}

// DeactivateRouteForSiteTx 在调用方事务内按站点维度 (site_id, path) 撤下激活路由。
func (m *Model) DeactivateRouteForSiteTx(ctx context.Context, tx *gorm.DB, projectID, siteID, path, pageID, presentationID string) error {
	sid := strings.TrimSpace(siteID)
	if sid == "" {
		return errSiteIDRequired
	}
	return m.deactivateRouteScope(tx.WithContext(ctx), projectID, sid, path, pageID, presentationID).
		Delete(&RouteEntity{}).Error
}

// DeactivateRoutesBatchTx 在调用方事务内按 path IN ? 一次批量撤下多条激活路径。
func (m *Model) DeactivateRoutesBatchTx(ctx context.Context, tx *gorm.DB, projectID string, paths []string, pageID, presentationID string) error {
	return m.deactivateRoutesBatchTx(ctx, tx, projectID, "", paths, pageID, presentationID)
}

// DeactivateRoutesBatchForSiteTx 在调用方事务内按站点维度 (site_id, path IN ?) 批量撤下激活路径。
func (m *Model) DeactivateRoutesBatchForSiteTx(ctx context.Context, tx *gorm.DB, projectID, siteID string, paths []string, pageID, presentationID string) error {
	if len(paths) == 0 {
		return nil
	}
	sid := strings.TrimSpace(siteID)
	if sid == "" {
		return errSiteIDRequired
	}
	return m.deactivateRoutesBatchTx(ctx, tx, projectID, sid, paths, pageID, presentationID)
}

func (m *Model) deactivateRoutesBatchTx(ctx context.Context, tx *gorm.DB, projectID, siteID string, paths []string, pageID, presentationID string) error {
	if len(paths) == 0 {
		return nil
	}
	q := tx.WithContext(ctx).Where("project_id = ? AND path IN ? AND route_kind = ?", projectID, paths, RouteActive)
	if siteID != "" {
		q = q.Where("site_id = ?", siteID)
	}
	switch {
	case strings.TrimSpace(presentationID) != "":
		q = q.Where("presentation_id = ?", strings.TrimSpace(presentationID))
	case strings.TrimSpace(pageID) != "":
		q = q.Where("page_id = ?", strings.TrimSpace(pageID))
	default:
		q = q.Where("page_id IS NOT NULL")
	}
	return q.Delete(&RouteEntity{}).Error
}

func (m *Model) DeactivateRoute(ctx context.Context, projectID, path, pageID, presentationID string) error {
	return rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
		return m.deactivateRouteScope(tx.WithContext(ctx), projectID, "", path, pageID, presentationID).
			Delete(&RouteEntity{}).Error
	})
}

// DeactivateRouteForSite 按站点维度 (site_id, path) 撤下激活路由。
func (m *Model) DeactivateRouteForSite(ctx context.Context, projectID, siteID, path, pageID, presentationID string) error {
	sid := strings.TrimSpace(siteID)
	if sid == "" {
		return errSiteIDRequired
	}
	return rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
		return m.deactivateRouteScope(tx.WithContext(ctx), projectID, sid, path, pageID, presentationID).
			Delete(&RouteEntity{}).Error
	})
}
