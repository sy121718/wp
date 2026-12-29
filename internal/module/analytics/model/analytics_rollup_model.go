package analyticsmodel

import (
	"context"
	"database/sql"
	"time"

	"gorm.io/gorm"

	"go_wp/pkg/rls"
)

const tableNameDailyStats = "page_views_daily"

const (
	ScopeAll  = "all"
	ScopePath = "path"
)

// DailyStatEntity 的 SiteID 为空时，统计工程内全部访问。
type DailyStatEntity struct {
	ProjectID string    `gorm:"column:project_id;not null"`
	Day       time.Time `gorm:"column:day;not null"`
	Scope     string    `gorm:"column:scope;not null"`
	Path      string    `gorm:"column:path;not null"`
	Views     int64     `gorm:"column:views;not null"`
	Visitors  int64     `gorm:"column:visitors;not null"`
	RolledAt  time.Time `gorm:"column:rolled_at;not null"`
	SiteID    *string   `gorm:"column:site_id"`
}

func (DailyStatEntity) TableName() string { return tableNameDailyStats }

const dailyStatViewWindow = "project_id = ? AND viewed_at >= ? AND viewed_at < ?"

// RollupDay 用同一份明细计算工程和允许站点的总计、路径统计。
// HAVING 只过滤站点分组，无归属或已移除站点的明细仍参加工程去重。
// 空分组 () 让没有访问的日期也保留一条工程总计，供补齐任务判断进度。
func (m *Model) RollupDay(ctx context.Context, projectID string, siteIDs []string, day, from, to time.Time) error {
	day = utcDayOf(day)
	dayDate := day.Format(time.DateOnly)
	return rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
		// 首次汇总尚无可锁行。并发补算同一工程同一天时，取锁后再开始读取明细。
		var acquired int
		if err := tx.Table("pg_advisory_xact_lock(hashtext(?), hashtext(?)) AS day_lock",
			"analytics.daily", projectID+":"+dayDate).Select("1").Row().Scan(&acquired); err != nil {
			return err
		}
		var rows []DailyStatEntity
		q := tx.Model(&PageViewEntity{}).
			Select(`site_id, CASE WHEN GROUPING(path) = 1 THEN ? ELSE ? END AS scope,
				COALESCE(path, '') AS path, COUNT(*) AS views,
				COUNT(DISTINCT NULLIF(visitor_hash, '')) AS visitors`, ScopeAll, ScopePath).
			Where(dailyStatViewWindow, projectID, from, to).
			Group("GROUPING SETS ((), (path), (site_id), (site_id, path))").
			Having("GROUPING(site_id) = 1 OR site_id IN ?", siteIDs)
		if err := q.Scan(&rows).Error; err != nil {
			return err
		}
		now := time.Now().UTC()
		for i := range rows {
			rows[i].ProjectID = projectID
			rows[i].Day = day
			rows[i].RolledAt = now
		}
		// 整日替换同时清理消失的路径和站点。批次写入失败时恢复原日报。
		if err := tx.Where("project_id = ? AND day = ?::date", projectID, dayDate).Delete(&DailyStatEntity{}).Error; err != nil {
			return err
		}
		return tx.CreateInBatches(&rows, 500).Error
	})
}

func (m *Model) ListProjectsWithViews(ctx context.Context, candidates []string) (ids []string, err error) {
	ids = make([]string, 0, len(candidates))
	for _, pid := range candidates {
		if cerr := ctx.Err(); cerr != nil {
			return ids, cerr
		}
		// 仅需确认是否有访问，避免每轮先对全部保留期内的明细计数。
		var found int
		if err = rls.InProjectScope(ctx, m.db, pid, func(tx *gorm.DB) error {
			return tx.Model(&PageViewEntity{}).Select("1").Where("project_id = ?", pid).Limit(1).Scan(&found).Error
		}); err != nil {
			return nil, err
		}
		if found > 0 {
			ids = append(ids, pid)
		}
	}
	return ids, nil
}

func utcDayOf(t time.Time) time.Time {
	u := t.UTC()
	return time.Date(u.Year(), u.Month(), u.Day(), 0, 0, 0, 0, time.UTC)
}

func (m *Model) EarliestViewDay(ctx context.Context, projectID string) (day time.Time, ok bool, err error) {

	var raw sql.NullTime
	err = rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
		return tx.Model(&PageViewEntity{}).
			Where("project_id = ?", projectID).
			Select("MIN(viewed_at) AS min_viewed_at").Scan(&raw).Error
	})
	if err != nil || !raw.Valid {
		return time.Time{}, false, err
	}
	return utcDayOf(raw.Time), true, nil
}

func (m *Model) LastRolledDay(ctx context.Context, projectID string) (day time.Time, ok bool, err error) {
	var raw sql.NullTime
	err = rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
		return tx.Table(tableNameDailyStats).
			Select("MAX(day) AS max_day").
			Where("project_id = ? AND site_id IS NULL AND scope = ?", projectID, ScopeAll).
			Scan(&raw).Error
	})
	if err != nil || !raw.Valid {
		return time.Time{}, false, err
	}
	return utcDayOf(raw.Time), true, nil
}

// dailyWindow 的两种筛选互斥，工程 UV 不能通过站点 UV 求和得到。
func dailyWindow(tx *gorm.DB, projectID, siteID, scope string, from, to time.Time) *gorm.DB {
	q := tx.Model(&DailyStatEntity{}).
		Where("project_id = ? AND scope = ? AND day >= ?::date AND day < ?::date", projectID, scope,
			from.UTC().Format(time.DateOnly), to.UTC().Format(time.DateOnly))
	if siteID == "" {
		return q.Where("site_id IS NULL")
	}
	return q.Where("site_id = ?", siteID)
}

func (m *Model) CountRolledDays(ctx context.Context, projectID, siteID string, from, to time.Time) (n int64, err error) {
	err = rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
		days := dailyWindow(tx, projectID, "", ScopeAll, from, to)
		if siteID != "" {
			// 站点无访问时不写空行。对于历史上只算过工程、或有迟到访问的日期，
			// 缺站点总计且仍有该站明细时不能视为已汇总。
			site := tx.Table(tableNameDailyStats+" AS s").Select("1").
				Where("s.project_id = ? AND s.site_id = ? AND s.scope = ?", projectID, siteID, ScopeAll).
				Where("s.day = " + tableNameDailyStats + ".day")
			days = days.Where("EXISTS (?) OR NOT EXISTS (?)", site, detailOnDay(tx, projectID, siteID))
		}
		return days.Count(&n).Error
	})
	return n, err
}

func detailOnDay(tx *gorm.DB, projectID, siteID string) *gorm.DB {
	detail := tx.Model(&PageViewEntity{}).Select("1").
		Where("project_id = ?", projectID).
		Where("viewed_at >= (" + tableNameDailyStats + ".day::timestamp AT TIME ZONE 'UTC')").
		Where("viewed_at < ((" + tableNameDailyStats + ".day + 1)::timestamp AT TIME ZONE 'UTC')")
	if siteID != "" {
		detail = detail.Where("site_id = ?", siteID)
	}
	return detail
}

// 仅当某天有流量且对应范围的明细已经清空，才回退为按日累计的访客人次。
func expiredDetailDays(tx *gorm.DB, projectID, siteID string, from, to time.Time) (int64, error) {
	var days int64
	err := dailyWindow(tx, projectID, siteID, ScopeAll, from, to).
		Where("views > 0 AND NOT EXISTS (?)", detailOnDay(tx, projectID, siteID)).Count(&days).Error
	return days, err
}

// CountExpiredDetailDays 返回工程在 [from, to) 内日汇总有流量但明细已被清理的天数。
func (m *Model) CountExpiredDetailDays(ctx context.Context, projectID string, from, to time.Time) (int64, error) {
	return rls.InProjectScopeTx(ctx, m.db, projectID, func(tx *gorm.DB) (int64, error) {
		return expiredDetailDays(tx, projectID, "", from, to)
	})
}

func (m *Model) RollupTotals(ctx context.Context, projectID, siteID string, from, to time.Time) (views, visitors, expiredDays int64, err error) {
	var agg struct {
		Visitors int64
		Views    int64
	}
	err = rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
		if err := dailyWindow(tx, projectID, siteID, ScopeAll, from, to).
			Select("COALESCE(SUM(views), 0) AS views, COALESCE(SUM(visitors), 0) AS visitors").
			Scan(&agg).Error; err != nil {
			return err
		}
		days, err := expiredDetailDays(tx, projectID, siteID, from, to)
		if err != nil {
			return err
		}
		expiredDays = days
		if days > 0 {
			return nil
		}
		q := tx.Model(&PageViewEntity{}).Select(colVisitors).Where(dailyStatViewWindow, projectID, from, to)
		if siteID != "" {
			q = q.Where("site_id = ?", siteID)
		}
		return q.Scan(&agg.Visitors).Error
	})
	if err != nil {
		return 0, 0, 0, err
	}
	return agg.Views, agg.Visitors, expiredDays, nil
}

func (m *Model) RollupByDay(ctx context.Context, projectID, siteID string, from, to time.Time) (rows []DayRow, err error) {
	err = rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
		return dailyWindow(tx, projectID, siteID, ScopeAll, from, to).
			Select("day, SUM(views) AS views, SUM(visitors) AS visitors").
			Group("day").Having("SUM(views) > 0").Order("day ASC").Scan(&rows).Error
	})
	return rows, err
}

func (m *Model) RollupPathTotal(ctx context.Context, projectID, siteID string, from, to time.Time) (total int64, err error) {

	err = rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
		return dailyWindow(tx, projectID, siteID, ScopePath, from, to).
			Select("COUNT(DISTINCT path) AS total").
			Scan(&total).Error
	})
	return total, err
}

// RollupPathViews 按指定路径集合统计 PV/UV（按天预聚合表口径）。
func (m *Model) RollupPathViews(ctx context.Context, projectID string, from, to time.Time, paths []string) (rows []PathRow, err error) {
	if len(paths) == 0 {
		return nil, nil
	}
	err = rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
		return dailyWindow(tx, projectID, "", ScopePath, from, to).
			Select("path, SUM(views) AS views, SUM(visitors) AS visitors").
			Where("path IN ?", paths).
			Group("path").Scan(&rows).Error
	})
	return rows, err
}

// RollupMaxPathViews 返回预聚合口径下单路径最大 PV（分页时 SharePct 仍以全局峰值为分母）。
func (m *Model) RollupMaxPathViews(ctx context.Context, projectID, siteID string, from, to time.Time) (max int64, err error) {
	err = rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
		var row struct {
			Views int64 `gorm:"column:views"`
		}
		if qerr := dailyWindow(tx, projectID, siteID, ScopePath, from, to).
			Select("SUM(views) AS views").
			Group("path").Order("views DESC").Limit(1).Scan(&row).Error; qerr != nil {
			return qerr
		}
		max = row.Views
		return nil
	})
	return max, err
}

func (m *Model) RollupByPath(ctx context.Context, projectID, siteID string, from, to time.Time, offset, limit int) (rows []PathRow, err error) {
	err = rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
		return dailyWindow(tx, projectID, siteID, ScopePath, from, to).
			Select("path, SUM(views) AS views, SUM(visitors) AS visitors").
			Group("path").Order("views DESC, path ASC").
			Offset(offset).Limit(limit).Scan(&rows).Error
	})
	return rows, err
}

func (m *Model) RollupByPathKeyset(ctx context.Context, projectID, siteID string, from, to time.Time, afterViews int64, afterPath string, limit int) (rows []PathRow, err error) {
	err = rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
		q := dailyWindow(tx, projectID, siteID, ScopePath, from, to).
			Select("path, SUM(views) AS views, SUM(visitors) AS visitors").
			Group("path")
		if afterPath != "" {
			q = q.Having("SUM(views) < ? OR (SUM(views) = ? AND path > ?)", afterViews, afterViews, afterPath)
		}
		return q.Order("views DESC, path ASC").Limit(limit).Scan(&rows).Error
	})
	return rows, err
}
