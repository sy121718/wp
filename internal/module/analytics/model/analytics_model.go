package analyticsmodel

import (
	"context"
	"time"

	"gorm.io/gorm"

	"go_wp/pkg/rls"
)

const tableNamePageViews = "page_views"

type PageViewEntity struct {
	ID           int64     `gorm:"column:id;primaryKey"`
	ProjectID    string    `gorm:"column:project_id;not null"`
	SiteID       *string   `gorm:"column:site_id"`
	Path         string    `gorm:"column:path;not null"`
	Lang         string    `gorm:"column:lang;not null"`
	SessionID    string    `gorm:"column:session_id;not null"`
	VisitorHash  string    `gorm:"column:visitor_hash;not null"`
	ReferrerHost string    `gorm:"column:referrer_host;not null"`
	UAClass      string    `gorm:"column:ua_class;not null"`
	IPHash       string    `gorm:"column:ip_hash;not null"`
	ViewedAt     time.Time `gorm:"column:viewed_at;not null"`
}

func (PageViewEntity) TableName() string { return tableNamePageViews }

type Model struct {
	db *gorm.DB
}

func NewModel(db *gorm.DB) *Model { return &Model{db: db} }

func (m *Model) DB(ctx context.Context) *gorm.DB {
	return m.db.WithContext(ctx).Model(&PageViewEntity{})
}

// InsertBatch 在同一工程事务内批量写入页面浏览（一次往返，由服务层缓冲后调用）。
func (m *Model) InsertBatch(ctx context.Context, rows []*PageViewEntity) error {
	if len(rows) == 0 {
		return nil
	}
	projectID := rows[0].ProjectID
	return rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
		return tx.Model(&PageViewEntity{}).CreateInBatches(rows, 200).Error
	})
}

func (m *Model) Insert(ctx context.Context, e *PageViewEntity) (err error) {
	return rls.InProjectScope(ctx, m.db, e.ProjectID, func(tx *gorm.DB) error {
		return tx.Model(&PageViewEntity{}).Create(e).Error
	})
}

type DayRow struct {
	Day      time.Time
	Views    int64
	Visitors int64
}

type PathRow struct {
	Path     string
	Views    int64
	Visitors int64
}

const (
	colViews    = "COUNT(*) AS views"
	colVisitors = "COUNT(DISTINCT NULLIF(visitor_hash, '')) AS visitors"
)

func (m *Model) CountRange(ctx context.Context, projectID string, from, to time.Time) (views, visitors int64, err error) {
	var row struct {
		Views    int64
		Visitors int64
	}
	err = rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
		return tx.Model(&PageViewEntity{}).
			Select(colViews+", "+colVisitors).
			Where("project_id = ? AND viewed_at >= ? AND viewed_at < ?", projectID, from, to).
			Scan(&row).Error
	})
	if err != nil {
		return 0, 0, err
	}
	return row.Views, row.Visitors, nil
}

func (m *Model) CountByDay(ctx context.Context, projectID string, from, to time.Time) (rows []DayRow, err error) {
	err = rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
		return tx.Model(&PageViewEntity{}).
			Select("(viewed_at AT TIME ZONE 'UTC')::date AS day, "+colViews+", "+colVisitors).
			Where("project_id = ? AND viewed_at >= ? AND viewed_at < ?", projectID, from, to).
			Group("day").Order("day ASC").Scan(&rows).Error
	})
	return rows, err
}

func (m *Model) CountByHour(ctx context.Context, projectID string, from, to time.Time) (rows []DayRow, err error) {
	err = rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
		return tx.Model(&PageViewEntity{}).
			Select("(date_trunc('hour', viewed_at AT TIME ZONE 'UTC') AT TIME ZONE 'UTC') AS day, "+colViews+", "+colVisitors).
			Where("project_id = ? AND viewed_at >= ? AND viewed_at < ?", projectID, from, to).
			Group("day").Order("day ASC").Scan(&rows).Error
	})
	return rows, err
}

func (m *Model) CountPathTotal(ctx context.Context, projectID string, from, to time.Time) (total int64, err error) {
	err = rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
		return tx.Model(&PageViewEntity{}).
			Select("COUNT(DISTINCT path)").
			Where("project_id = ? AND viewed_at >= ? AND viewed_at < ?", projectID, from, to).
			Scan(&total).Error
	})
	return total, err
}

func (m *Model) DeleteViewsBefore(ctx context.Context, projectID string, cutoff time.Time) (int64, error) {
	var res *gorm.DB
	err := rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
		res = tx.Model(&PageViewEntity{}).Where("project_id = ? AND viewed_at < ?", projectID, cutoff).Delete(&PageViewEntity{})
		return res.Error
	})
	if err != nil {
		return 0, err
	}
	return res.RowsAffected, nil
}

// CountMaxPathViews 返回窗口内单路径最大 PV（分页时 SharePct 仍以全局峰值为分母）。
func (m *Model) CountMaxPathViews(ctx context.Context, projectID string, from, to time.Time) (max int64, err error) {
	err = rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
		var row struct {
			Views int64 `gorm:"column:views"`
		}
		if qerr := tx.Model(&PageViewEntity{}).
			Select(colViews).
			Where("project_id = ? AND viewed_at >= ? AND viewed_at < ?", projectID, from, to).
			Group("path").Order("views DESC").Limit(1).Scan(&row).Error; qerr != nil {
			return qerr
		}
		max = row.Views
		return nil
	})
	return max, err
}

func (m *Model) CountByPath(ctx context.Context, projectID string, from, to time.Time, offset, limit int) (rows []PathRow, err error) {
	err = rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
		return tx.Model(&PageViewEntity{}).
			Select("path, "+colViews+", "+colVisitors).
			Where("project_id = ? AND viewed_at >= ? AND viewed_at < ?", projectID, from, to).
			Group("path").Order("views DESC, path ASC").
			Offset(offset).Limit(limit).Scan(&rows).Error
	})
	return rows, err
}

// CountByPathKeyset 在明细表按 (views DESC, path ASC) 游标翻页。
func (m *Model) CountByPathKeyset(ctx context.Context, projectID string, from, to time.Time, afterViews int64, afterPath string, limit int) (rows []PathRow, err error) {
	err = rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
		q := tx.Model(&PageViewEntity{}).
			Select("path, "+colViews+", "+colVisitors).
			Where("project_id = ? AND viewed_at >= ? AND viewed_at < ?", projectID, from, to).
			Group("path")
		if afterPath != "" {
			q = q.Having("COUNT(*) < ? OR (COUNT(*) = ? AND path > ?)", afterViews, afterViews, afterPath)
		}
		return q.Order("views DESC, path ASC").Limit(limit).Scan(&rows).Error
	})
	return rows, err
}

// CountPathViews 按指定路径集合统计 PV/UV（明细表口径）。
func (m *Model) CountPathViews(ctx context.Context, projectID string, from, to time.Time, paths []string) (rows []PathRow, err error) {
	if len(paths) == 0 {
		return nil, nil
	}
	err = rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
		return tx.Model(&PageViewEntity{}).
			Select("path, "+colViews+", "+colVisitors).
			Where("project_id = ? AND viewed_at >= ? AND viewed_at < ? AND path IN ?", projectID, from, to, paths).
			Group("path").Scan(&rows).Error
	})
	return rows, err
}

// RecentViews 只取时间窗口内最近一段明细，避免总览请求扫描全部会话历史。
func (m *Model) RecentViews(ctx context.Context, projectID string, from, to time.Time, limit int) (rows []PageViewEntity, err error) {
	err = rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
		return tx.Model(&PageViewEntity{}).Select("session_id, visitor_hash, path, viewed_at").
			Where("project_id = ? AND viewed_at >= ? AND viewed_at < ? AND session_id <> '' AND visitor_hash <> ''", projectID, from, to).
			Order("viewed_at DESC, id DESC").Limit(limit).Find(&rows).Error
	})
	return rows, err
}
