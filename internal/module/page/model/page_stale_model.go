package pagemodel

import (
	"context"
	"errors"
	"strings"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"go_wp/pkg/rls"
)

const staleTitleExpr = "COALESCE(NULLIF(BTRIM(draft_document #>> '{settings,seo,title}'), ''), '')"

const (
	StaleOrderUpdateTime = "update_time"

	StaleOrderDraftPath = "draft_path"

	StaleOrderTitle = "title"

	StaleOrderID = "id"
)

const (
	DefaultStaleListLimit = 50

	MaxStaleListLimit = 500
)

var ErrInvalidStaleOrder = errors.New("page: 待重建清单的排序键不在白名单里")

var staleOrderKeys = map[string]struct{}{
	StaleOrderUpdateTime: {},
	StaleOrderDraftPath:  {},
	StaleOrderTitle:      {},
	StaleOrderID:         {},
}

func NormalizeStaleOrder(orderBy string) (string, error) {
	key := strings.TrimSpace(orderBy)
	if key == "" {
		return StaleOrderUpdateTime, nil
	}
	if _, ok := staleOrderKeys[key]; !ok {
		return "", ErrInvalidStaleOrder
	}
	return key, nil
}

func NormalizeStaleListLimit(limit int) int {
	if limit <= 0 {
		return DefaultStaleListLimit
	}
	if limit > MaxStaleListLimit {
		return MaxStaleListLimit
	}
	return limit
}

type StalePageRow struct {
	ID        string `gorm:"column:id"`
	ProjectID string `gorm:"column:project_id"`
	Title     string `gorm:"column:title"`
	DraftPath string `gorm:"column:draft_path"`

	ActivePath *string   `gorm:"column:active_path"`
	Stale      bool      `gorm:"column:stale"`
	UpdatedAt  time.Time `gorm:"column:update_time"`

	RebuildFailedAt    *time.Time `gorm:"column:rebuild_failed_at"`
	RebuildFailedStage *string    `gorm:"column:rebuild_failed_stage"`
}

func stalePageSelect() string {
	return "id, project_id, " + staleTitleExpr + " AS title, draft_path, active_path, stale, update_time, " +
		"rebuild_failed_at, rebuild_failed_stage"
}

func staleOrderClause(column string, descending bool) string {
	dir := "ASC"
	if descending {
		dir = "DESC"
	}
	return column + " " + dir + ", id ASC"
}

// StaleFilter 使用页面实际展示的线上路径、草稿路径或 ID 匹配字面关键字。
type StaleFilter struct {
	ProjectID, PathKeyword string
	IDs                    []string
}

func (f StaleFilter) query(tx *gorm.DB) *gorm.DB {
	q := tx.Model(&PageEntity{}).Where("project_id = ? AND deleted_at IS NULL AND stale = true", f.ProjectID)
	if f.PathKeyword != "" {
		q = q.Where("strpos(lower(coalesce(nullif(btrim(active_path), ''), nullif(btrim(draft_path), ''), id::text)), lower(?)) > 0", f.PathKeyword)
	}
	if len(f.IDs) > 0 {
		q = q.Where("id IN ?", f.IDs)
	}
	return q
}

func (m *Model) ListStale(ctx context.Context, filter StaleFilter, limit int, orderBy string, descending bool) (list []StalePageRow, err error) {
	if filter.ProjectID == "" {
		return nil, ErrProjectRequired
	}
	key, err := NormalizeStaleOrder(orderBy)
	if err != nil {
		return nil, err
	}
	if limit <= 0 {
		return nil, nil
	}
	err = rls.InProjectScope(ctx, m.db, filter.ProjectID, func(tx *gorm.DB) error {
		return filter.query(tx).Select(stalePageSelect()).Order(staleOrderClause(key, descending)).Limit(limit).Scan(&list).Error
	})
	return list, err
}

func (m *Model) CountStale(ctx context.Context, filter StaleFilter) (n int64, err error) {
	if filter.ProjectID == "" {
		return 0, ErrProjectRequired
	}
	err = rls.InProjectScope(ctx, m.db, filter.ProjectID, func(tx *gorm.DB) error {
		return filter.query(tx).Count(&n).Error
	})
	return n, err
}

func (m *Model) ListStaleIDs(ctx context.Context, filter StaleFilter) (ids []string, err error) {
	if filter.ProjectID == "" {
		return nil, ErrProjectRequired
	}
	err = rls.InProjectScope(ctx, m.db, filter.ProjectID, func(tx *gorm.DB) error {
		return filter.query(tx).Order("id ASC").Pluck("id", &ids).Error
	})
	return ids, err
}

func (m *Model) ListBriefsByIDs(ctx context.Context, projectID string, ids []string, limit int, orderBy string, descending bool) (list []StalePageRow, err error) {
	if strings.TrimSpace(projectID) == "" {
		return nil, ErrProjectRequired
	}
	if len(ids) == 0 {
		return nil, nil
	}
	key, oerr := NormalizeStaleOrder(orderBy)
	if oerr != nil {
		return nil, oerr
	}
	column := key
	limit = NormalizeStaleListLimit(limit)
	err = rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
		return tx.Model(&PageEntity{}).
			Select(stalePageSelect()).
			Where("project_id = ? AND id IN ? AND deleted_at IS NULL", projectID, ids).
			Order(staleOrderClause(column, descending)).
			Limit(limit).
			Scan(&list).Error
	})
	return list, err
}

func (m *Model) MarkRebuildFailure(ctx context.Context, projectID, pageID, stage string, at time.Time) error {
	if strings.TrimSpace(projectID) == "" {
		return ErrProjectRequired
	}
	return rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
		return tx.WithContext(ctx).Model(&PageEntity{}).
			Where("id = ? AND project_id = ?", pageID, projectID).
			Updates(map[string]any{
				"stale":                true,
				"rebuild_failed_at":    at.UTC(),
				"rebuild_failed_stage": stage,
			}).Error
	})
}

func (m *Model) ClearRebuildFailure(ctx context.Context, projectID, pageID string) error {
	if strings.TrimSpace(projectID) == "" {
		return ErrProjectRequired
	}
	return rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
		return tx.WithContext(ctx).Model(&PageEntity{}).
			Where("id = ? AND project_id = ?", pageID, projectID).
			Updates(map[string]any{
				"rebuild_failed_at":    nil,
				"rebuild_failed_stage": nil,
			}).Error
	})
}

// FinishRebuild 只解除本批开始时已观察到的失败。未发布的重建不提供发布语言，
// 即使已有旧的发布记录也只能移除失败痕迹，不改变页面的待发布状态。
func (m *Model) FinishRebuild(ctx context.Context, page *PageEntity, requiredLangs []string) error {
	if page == nil || strings.TrimSpace(page.ProjectID) == "" {
		return ErrProjectRequired
	}
	if page.RebuildFailedAt == nil {
		return nil
	}
	return rls.InProjectScope(ctx, m.db, page.ProjectID, func(tx *gorm.DB) error {
		var current PageEntity
		locked := tx.WithContext(ctx).Model(&PageEntity{}).Select("id", "active_artifact_id").
			Clauses(clause.Locking{Strength: "UPDATE"}).
			Where("id = ? AND project_id = ? AND deleted_at IS NULL", page.ID, page.ProjectID).
			Where("input_version = ? AND rebuild_failed_at = ?", page.InputVersion, *page.RebuildFailedAt).
			Limit(1).Find(&current)
		if locked.Error != nil || locked.RowsAffected == 0 {
			return locked.Error
		}
		updates := map[string]any{"rebuild_failed_at": nil, "rebuild_failed_stage": nil}
		if current.ActiveArtifactID != nil && len(requiredLangs) > 0 {
			aligned, err := publicationsAlignedTx(ctx, tx, page.ID, page.InputVersion, requiredLangs)
			if err != nil {
				return err
			}
			if aligned {
				updates["stale"] = false
			}
		}
		return tx.WithContext(ctx).Model(&PageEntity{}).
			Where("id = ? AND project_id = ?", page.ID, page.ProjectID).Updates(updates).Error
	})
}
