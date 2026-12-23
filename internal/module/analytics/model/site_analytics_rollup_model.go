package analyticsmodel

import (
	"context"
	"fmt"
	"time"

	"go_wp/pkg/rls"

	"gorm.io/gorm"
)

const tableNameSitePageViewsDaily = "site_page_views_daily"

// SiteDailyStatEntity 是站点级每日访问预聚合行。
// PV 可跨站求和；工程日 UV 直接对工程当日明细去重，站点日 UV 在各站内去重。
type SiteDailyStatEntity struct {
	ProjectID string    `gorm:"column:project_id;primaryKey"`
	SiteID    string    `gorm:"column:site_id;primaryKey"`
	Day       time.Time `gorm:"column:day;primaryKey"`
	Scope     string    `gorm:"column:scope;primaryKey"`
	Path      string    `gorm:"column:path;primaryKey"`
	Views     int64     `gorm:"column:views;not null"`
	Visitors  int64     `gorm:"column:visitors;not null"`
	RolledAt  time.Time `gorm:"column:rolled_at;not null"`
}

func (SiteDailyStatEntity) TableName() string { return tableNameSitePageViewsDaily }

// RollupSiteDay 幂等重算指定工程某一天（[dayStart, dayEnd)）的站点级 all 与 path 汇总。
func (m *Model) RollupSiteDay(ctx context.Context, projectID string, day time.Time, dayStart, dayEnd time.Time) error {
	dayDate := day.Format("2006-01-02")
	dayUTC := time.Date(day.Year(), day.Month(), day.Day(), 0, 0, 0, 0, time.UTC)
	now := time.Now().UTC()
	return rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
		tx = tx.WithContext(ctx)
		if err := tx.Where("project_id = ? AND day = ?::date", projectID, dayDate).
			Delete(&SiteDailyStatEntity{}).Error; err != nil {
			return err
		}

		// 仅汇总仍存在于 sites 表的站点：page_views 无外键，站点删除后残留明细若直接写入会触发 FK 违例并阻塞整工程汇总。
		const activeSiteFilter = " AND site_id IS NOT NULL AND EXISTS (SELECT 1 FROM sites s WHERE s.id = page_views.site_id AND s.project_id = page_views.project_id)"

		// 站点级总计（scope = 'all', path = ''）
		var allRows []struct {
			SiteID   string `gorm:"column:site_id"`
			Views    int64  `gorm:"column:views"`
			Visitors int64  `gorm:"column:visitors"`
		}
		if err := tx.Model(&PageViewEntity{}).
			Select("site_id, "+dailyStatViewCountSelect).
			Where(dailyStatViewWindow+activeSiteFilter, projectID, dayStart, dayEnd).
			Group("site_id").
			Scan(&allRows).Error; err != nil {
			return err
		}

		// 站点级路径汇总（scope = 'path'）
		var pathRows []struct {
			SiteID   string `gorm:"column:site_id"`
			Path     string `gorm:"column:path"`
			Views    int64  `gorm:"column:views"`
			Visitors int64  `gorm:"column:visitors"`
		}
		if err := tx.Model(&PageViewEntity{}).
			Select("site_id, path, "+dailyStatViewCountSelect).
			Where(dailyStatViewWindow+activeSiteFilter, projectID, dayStart, dayEnd).
			Group("site_id, path").
			Scan(&pathRows).Error; err != nil {
			return err
		}

		if len(allRows) == 0 && len(pathRows) == 0 {
			return nil
		}

		rows := make([]SiteDailyStatEntity, 0, len(allRows)+len(pathRows))
		for _, r := range allRows {
			rows = append(rows, SiteDailyStatEntity{
				ProjectID: projectID,
				SiteID:    r.SiteID,
				Day:       dayUTC,
				Scope:     ScopeAll,
				Path:      "",
				Views:     r.Views,
				Visitors:  r.Visitors,
				RolledAt:  now,
			})
		}
		for _, r := range pathRows {
			rows = append(rows, SiteDailyStatEntity{
				ProjectID: projectID,
				SiteID:    r.SiteID,
				Day:       dayUTC,
				Scope:     ScopePath,
				Path:      r.Path,
				Views:     r.Views,
				Visitors:  r.Visitors,
				RolledAt:  now,
			})
		}
		return tx.CreateInBatches(&rows, 500).Error
	})
}

const (
	siteDailyStatViewWindow = "project_id = ? AND site_id = ? AND viewed_at >= ? AND viewed_at < ?"
	siteRollupScopeWindow   = "project_id = ? AND site_id = ? AND scope = ? AND day >= ?::date AND day < ?::date"
)

// CountSiteRolledDays 统计窗口内指定站点已完成预聚合的天数（scope = 'all'）。
func (m *Model) CountSiteRolledDays(ctx context.Context, projectID, siteID string, from, to time.Time) (n int64, err error) {
	err = rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
		return tx.Table(tableNameSitePageViewsDaily).
			Where(siteRollupScopeWindow, projectID, siteID, ScopeAll, from, to).
			Count(&n).Error
	})
	return n, err
}

// RollupSiteTotals 返回指定站点在 [from, to) 内的预聚合 PV 与去重 UV。
// PV 取自 site_page_views_daily；跨天 UV 对仍保留明细的天按 site_id 精确去重，
// 对明细已过保留期清理的天累加其日汇总 UV，避免部分过期时静默少算。
func (m *Model) RollupSiteTotals(ctx context.Context, projectID, siteID string, from, to time.Time) (views, visitors int64, err error) {
	var agg struct {
		Views int64 `gorm:"column:views"`
	}
	var uv struct {
		Visitors int64 `gorm:"column:visitors"`
	}
	var expired struct {
		Visitors int64 `gorm:"column:visitors"`
		Days     int64 `gorm:"column:days"`
	}
	err = rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
		if derr := tx.Table(tableNameSitePageViewsDaily).
			Select("COALESCE(SUM(views), 0) AS views").
			Where(siteRollupScopeWindow, projectID, siteID, ScopeAll, from, to).
			Scan(&agg).Error; derr != nil {
			return derr
		}
		if derr := tx.Model(&PageViewEntity{}).
			Select(colVisitors).
			Where(siteDailyStatViewWindow, projectID, siteID, from, to).
			Scan(&uv).Error; derr != nil {
			return derr
		}
		if derr := tx.Raw(
			`SELECT COALESCE(SUM(d.visitors), 0) AS visitors, COUNT(*) AS days
			 FROM `+tableNameSitePageViewsDaily+` d
			 WHERE d.project_id = ? AND d.site_id = ? AND d.scope = ? AND d.day >= ?::date AND d.day < ?::date AND d.views > 0
			   AND NOT EXISTS (
			     SELECT 1 FROM `+tableNamePageViews+` v
			     WHERE v.project_id = d.project_id
			       AND v.site_id = d.site_id
			       AND v.viewed_at >= (d.day::timestamp AT TIME ZONE 'UTC')
			       AND v.viewed_at < ((d.day + 1)::timestamp AT TIME ZONE 'UTC')
			   )`,
			projectID, siteID, ScopeAll, from, to,
		).Scan(&expired).Error; derr != nil {
			return derr
		}
		if expired.Days > 0 {
			uv.Visitors += expired.Visitors
		}
		return nil
	})
	if err != nil {
		return 0, 0, err
	}
	return agg.Views, uv.Visitors, nil
}

// RollupSiteByDay 返回指定站点在 [from, to) 内按天汇总的趋势序列（site_page_views_daily）。
func (m *Model) RollupSiteByDay(ctx context.Context, projectID, siteID string, from, to time.Time) (rows []DayRow, err error) {
	err = rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
		return tx.Table(tableNameSitePageViewsDaily).
			Select("day, SUM(views) AS views, SUM(visitors) AS visitors").
			Where(siteRollupScopeWindow, projectID, siteID, ScopeAll, from, to).
			Group("day").Having("SUM(views) > 0").Order("day ASC").Scan(&rows).Error
	})
	return rows, err
}

// RollupSitePathTotal 返回指定站点在预聚合口径下的去重路径总数。
func (m *Model) RollupSitePathTotal(ctx context.Context, projectID, siteID string, from, to time.Time) (total int64, err error) {
	err = rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
		return tx.Table(tableNameSitePageViewsDaily).
			Select("COUNT(DISTINCT path) AS total").
			Where(siteRollupScopeWindow, projectID, siteID, ScopePath, from, to).
			Scan(&total).Error
	})
	return total, err
}

// RollupSiteMaxPathViews 返回指定站点在预聚合口径下的单路径最大 PV。
func (m *Model) RollupSiteMaxPathViews(ctx context.Context, projectID, siteID string, from, to time.Time) (max int64, err error) {
	err = rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
		var row struct {
			Views int64 `gorm:"column:views"`
		}
		if qerr := tx.Table(tableNameSitePageViewsDaily).
			Select("SUM(views) AS views").
			Where(siteRollupScopeWindow, projectID, siteID, ScopePath, from, to).
			Group("path").Order("views DESC").Limit(1).Scan(&row).Error; qerr != nil {
			return qerr
		}
		max = row.Views
		return nil
	})
	return max, err
}

// RollupSiteByPath 返回指定站点在预聚合口径下的路径排行（offset/limit 分页）。
func (m *Model) RollupSiteByPath(ctx context.Context, projectID, siteID string, from, to time.Time, offset, limit int) (rows []PathRow, err error) {
	err = rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
		return tx.Table(tableNameSitePageViewsDaily).
			Select("path, SUM(views) AS views, SUM(visitors) AS visitors").
			Where(siteRollupScopeWindow, projectID, siteID, ScopePath, from, to).
			Group("path").Order("views DESC, path ASC").
			Offset(offset).Limit(limit).Scan(&rows).Error
	})
	return rows, err
}

// RollupSiteByPathKeyset 返回指定站点在预聚合口径下的路径排行（keyset 分页）。
func (m *Model) RollupSiteByPathKeyset(ctx context.Context, projectID, siteID string, from, to time.Time, afterViews int64, afterPath string, limit int) (rows []PathRow, err error) {
	err = rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
		q := tx.Table(tableNameSitePageViewsDaily).
			Select("path, SUM(views) AS views, SUM(visitors) AS visitors").
			Where(siteRollupScopeWindow, projectID, siteID, ScopePath, from, to).
			Group("path")
		if afterPath != "" {
			q = q.Having("SUM(views) < ? OR (SUM(views) = ? AND path > ?)", afterViews, afterViews, afterPath)
		}
		return q.Order("views DESC, path ASC").Limit(limit).Scan(&rows).Error
	})
	return rows, err
}

// CountSiteRange 在明细表按 site_id 统计 [from, to) 内的 PV 与去重 UV。
func (m *Model) CountSiteRange(ctx context.Context, projectID, siteID string, from, to time.Time) (views, visitors int64, err error) {
	var row struct {
		Views    int64
		Visitors int64
	}
	err = rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
		return tx.Model(&PageViewEntity{}).
			Select(colViews+", "+colVisitors).
			Where(siteDailyStatViewWindow, projectID, siteID, from, to).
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
			Where(siteDailyStatViewWindow, projectID, siteID, from, to).
			Group("day").Order("day ASC").Scan(&rows).Error
	})
	return rows, err
}

// CountSiteByHour 在明细表按 site_id 返回按小时 UTC 分桶的 PV/UV。
func (m *Model) CountSiteByHour(ctx context.Context, projectID, siteID string, from, to time.Time) (rows []DayRow, err error) {
	err = rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
		return tx.Model(&PageViewEntity{}).
			Select("(date_trunc('hour', viewed_at AT TIME ZONE 'UTC') AT TIME ZONE 'UTC') AS day, "+colViews+", "+colVisitors).
			Where(siteDailyStatViewWindow, projectID, siteID, from, to).
			Group("day").Order("day ASC").Scan(&rows).Error
	})
	return rows, err
}

// CountSitePathTotal 在明细表按 site_id 返回去重路径总数。
func (m *Model) CountSitePathTotal(ctx context.Context, projectID, siteID string, from, to time.Time) (total int64, err error) {
	err = rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
		return tx.Model(&PageViewEntity{}).
			Select("COUNT(DISTINCT path)").
			Where(siteDailyStatViewWindow, projectID, siteID, from, to).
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
			Where(siteDailyStatViewWindow, projectID, siteID, from, to).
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
			Where(siteDailyStatViewWindow, projectID, siteID, from, to).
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
			Where(siteDailyStatViewWindow, projectID, siteID, from, to).
			Group("path")
		if afterPath != "" {
			q = q.Having("COUNT(*) < ? OR (COUNT(*) = ? AND path > ?)", afterViews, afterViews, afterPath)
		}
		return q.Order("views DESC, path ASC").Limit(limit).Scan(&rows).Error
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
			Where(siteDailyStatViewWindow, projectID, siteID, from, to).
			Group(column).Order("views DESC, value ASC").
			Limit(limit).Scan(&rows).Error
	})
	return rows, err
}

// RecentSiteViews 在明细表按 site_id 返回窗口内最近访问明细（用于会话轨迹）。
func (m *Model) RecentSiteViews(ctx context.Context, projectID, siteID string, from, to time.Time, limit int) (rows []PageViewEntity, err error) {
	err = rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
		return tx.Model(&PageViewEntity{}).Select("session_id, visitor_hash, path, viewed_at").
			Where(siteDailyStatViewWindow+" AND session_id <> '' AND visitor_hash <> ''", projectID, siteID, from, to).
			Order("viewed_at DESC, id DESC").Limit(limit).Find(&rows).Error
	})
	return rows, err
}
