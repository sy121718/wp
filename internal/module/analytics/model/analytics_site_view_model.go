package analyticsmodel

import (
	"context"
	"fmt"
	"time"

	"gorm.io/gorm"

	"go_wp/pkg/rls"
)

const siteViewWindow = "project_id = ? AND site_id = ? AND viewed_at >= ? AND viewed_at < ?"

// CountSiteRange 在明细表按 site_id 统计 [from, to) 内的 PV 与去重 UV。
func (m *Model) CountSiteRange(ctx context.Context, projectID, siteID string, from, to time.Time) (views, visitors int64, err error) {
	var row struct {
		Views    int64
		Visitors int64
	}
	err = rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
		return tx.Model(&PageViewEntity{}).
			Select(colViews+", "+colVisitors).
			Where(siteViewWindow, projectID, siteID, from, to).
			Scan(&row).Error
	})
	if err != nil {
		return 0, 0, err
	}
	return row.Views, row.Visitors, nil
}

// CountSiteByDay 在明细表按 site_id 返回按天 UTC 分桶的 PV/UV。
func (m *Model) CountSiteByDay(ctx context.Context, projectID, siteID string, from, to time.Time) (rows []DayRow, err error) {
	err = rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
		return tx.Model(&PageViewEntity{}).
			Select("(viewed_at AT TIME ZONE 'UTC')::date AS day, "+colViews+", "+colVisitors).
			Where(siteViewWindow, projectID, siteID, from, to).
			Group("day").Order("day ASC").Scan(&rows).Error
	})
	return rows, err
}

// CountSiteByHour 在明细表按 site_id 返回按小时 UTC 分桶的 PV/UV。
func (m *Model) CountSiteByHour(ctx context.Context, projectID, siteID string, from, to time.Time) (rows []DayRow, err error) {
	err = rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
		return tx.Model(&PageViewEntity{}).
			Select("(date_trunc('hour', viewed_at AT TIME ZONE 'UTC') AT TIME ZONE 'UTC') AS day, "+colViews+", "+colVisitors).
			Where(siteViewWindow, projectID, siteID, from, to).
			Group("day").Order("day ASC").Scan(&rows).Error
	})
	return rows, err
}

// CountSitePathTotal 在明细表按 site_id 返回去重路径总数。
func (m *Model) CountSitePathTotal(ctx context.Context, projectID, siteID string, from, to time.Time) (total int64, err error) {
	err = rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
		return tx.Model(&PageViewEntity{}).
			Select("COUNT(DISTINCT path)").
			Where(siteViewWindow, projectID, siteID, from, to).
			Scan(&total).Error
	})
	return total, err
}

// CountSiteMaxPathViews 在明细表按 site_id 返回单路径最大 PV。
func (m *Model) CountSiteMaxPathViews(ctx context.Context, projectID, siteID string, from, to time.Time) (max int64, err error) {
	err = rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
		var row struct {
			Views int64 `gorm:"column:views"`
		}
		if qerr := tx.Model(&PageViewEntity{}).
			Select(colViews).
			Where(siteViewWindow, projectID, siteID, from, to).
			Group("path").Order("views DESC").Limit(1).Scan(&row).Error; qerr != nil {
			return qerr
		}
		max = row.Views
		return nil
	})
	return max, err
}

// CountSiteByPath 在明细表按 site_id 返回路径排行。
func (m *Model) CountSiteByPath(ctx context.Context, projectID, siteID string, from, to time.Time, offset, limit int) (rows []PathRow, err error) {
	err = rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
		return tx.Model(&PageViewEntity{}).
			Select("path, "+colViews+", "+colVisitors).
			Where(siteViewWindow, projectID, siteID, from, to).
			Group("path").Order("views DESC, path ASC").
			Offset(offset).Limit(limit).Scan(&rows).Error
	})
	return rows, err
}

// CountSiteByPathKeyset 在明细表按 site_id 使用 (views DESC, path ASC) 游标翻页。
func (m *Model) CountSiteByPathKeyset(ctx context.Context, projectID, siteID string, from, to time.Time, afterViews int64, afterPath string, limit int) (rows []PathRow, err error) {
	err = rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
		q := tx.Model(&PageViewEntity{}).
			Select("path, "+colViews+", "+colVisitors).
			Where(siteViewWindow, projectID, siteID, from, to).
			Group("path")
		if afterPath != "" {
			q = q.Having("COUNT(*) < ? OR (COUNT(*) = ? AND path > ?)", afterViews, afterViews, afterPath)
		}
		return q.Order("views DESC, path ASC").Limit(limit).Scan(&rows).Error
	})
	return rows, err
}

// CountSitePathViews 按指定路径集合与 site_id 统计 PV/UV（明细表口径）。
func (m *Model) CountSitePathViews(ctx context.Context, projectID, siteID string, from, to time.Time, paths []string) (rows []PathRow, err error) {
	if len(paths) == 0 {
		return nil, nil
	}
	err = rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
		return tx.Model(&PageViewEntity{}).
			Select("path, "+colViews+", "+colVisitors).
			Where(siteViewWindow+" AND path IN ?", projectID, siteID, from, to, paths).
			Group("path").Scan(&rows).Error
	})
	return rows, err
}

// CountSiteByDimension 在明细表按 site_id 返回指定维度的 PV/UV 排行。
func (m *Model) CountSiteByDimension(ctx context.Context, projectID, siteID string, from, to time.Time,
	dimension string, limit int) (rows []DimensionRow, err error) {
	column, ok := dimensionColumns[dimension]
	if !ok {
		return nil, fmt.Errorf("未知的统计维度: %q", dimension)
	}
	if limit <= 0 {
		return nil, nil
	}
	err = rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
		return tx.Model(&PageViewEntity{}).
			Select(column+" AS value, "+colViews+", "+colVisitors).
			Where(siteViewWindow, projectID, siteID, from, to).
			Group(column).Order("views DESC, value ASC").
			Limit(limit).Scan(&rows).Error
	})
	return rows, err
}

// RecentSiteViews 在明细表按 site_id 返回窗口内最近访问明细（用于会话轨迹）。
func (m *Model) RecentSiteViews(ctx context.Context, projectID, siteID string, from, to time.Time, limit int) (rows []PageViewEntity, err error) {
	err = rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
		return tx.Model(&PageViewEntity{}).Select("session_id, visitor_hash, path, viewed_at").
			Where(siteViewWindow+" AND session_id <> '' AND visitor_hash <> ''", projectID, siteID, from, to).
			Order("viewed_at DESC, id DESC").Limit(limit).Find(&rows).Error
	})
	return rows, err
}
