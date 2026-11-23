package seomodel

import (
	"context"
	"errors"
	"time"

	"gorm.io/gorm"

	"go_wp/pkg/rls"
)

// IndexSnapshot 是 Page Indexing 的一份快照事实。
type IndexSnapshot struct {
	ID         int64     `gorm:"column:id;primaryKey"`
	ProjectID  string    `gorm:"column:project_id"`
	ObservedAt time.Time `gorm:"column:observed_at"`
	ReportDate time.Time `gorm:"column:report_date"`
	Indexed    int       `gorm:"column:indexed"`
	NotIndexed int       `gorm:"column:not_indexed"`
	Total      int       `gorm:"column:total"`
	Reasons    RawJSON   `gorm:"column:reasons;type:jsonb"`
	ReasonSum  int       `gorm:"column:reason_sum"`
	Source     string    `gorm:"column:source"`
	Evidence   RawJSON   `gorm:"column:evidence;type:jsonb"`
	CreateTime time.Time `gorm:"column:create_time;autoCreateTime"`
}

func (IndexSnapshot) TableName() string { return "seo_index_snapshots" }

// IndexURL 是快照下的一条 URL 证据。
type IndexURL struct {
	ID          int64      `gorm:"column:id;primaryKey"`
	ProjectID   string     `gorm:"column:project_id"`
	SnapshotID  int64      `gorm:"column:snapshot_id"`
	URL         string     `gorm:"column:url"`
	State       string     `gorm:"column:state"`
	Reason      string     `gorm:"column:reason"`
	LastCrawled *time.Time `gorm:"column:last_crawled"`
	CreateTime  time.Time  `gorm:"column:create_time;autoCreateTime"`
}

func (IndexURL) TableName() string { return "seo_index_urls" }

// SitemapURL 是 Sitemap 中的一个地址。
type SitemapURL struct {
	ID         int64      `gorm:"column:id;primaryKey"`
	ProjectID  string     `gorm:"column:project_id"`
	URL        string     `gorm:"column:url"`
	Lastmod    *time.Time `gorm:"column:lastmod"`
	Source     string     `gorm:"column:source"`
	ObservedAt time.Time  `gorm:"column:observed_at"`
	CreateTime time.Time  `gorm:"column:create_time;autoCreateTime"`
}

func (SitemapURL) TableName() string { return "seo_sitemap_urls" }

// SitemapSync 是一次 Sitemap 同步批次。
type SitemapSync struct {
	ID         int64     `gorm:"column:id;primaryKey"`
	ProjectID  string    `gorm:"column:project_id"`
	Source     string    `gorm:"column:source"`
	ObservedAt time.Time `gorm:"column:observed_at"`
	URLCount   int       `gorm:"column:url_count"`
	Status     string    `gorm:"column:status"`
	Error      string    `gorm:"column:error"`
	CreateTime time.Time `gorm:"column:create_time;autoCreateTime"`
}

func (SitemapSync) TableName() string { return "seo_sitemap_syncs" }

// ReplaceIndexSnapshot 在一个工程事务里覆盖同报表日的快照及 URL 证据。
func (m *Model) ReplaceIndexSnapshot(ctx context.Context, projectID string, snapshot *IndexSnapshot, urls []IndexURL) error {
	return rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
		snapshot.ProjectID = projectID
		if err := tx.Where("project_id = ? AND report_date = ?", projectID, snapshot.ReportDate).
			Delete(&IndexSnapshot{}).Error; err != nil {
			return err
		}
		if err := tx.Create(snapshot).Error; err != nil {
			return err
		}
		for i := range urls {
			urls[i].ProjectID = projectID
			urls[i].SnapshotID = snapshot.ID
		}
		if len(urls) > 0 {
			return tx.CreateInBatches(urls, 500).Error
		}
		return nil
	})
}

// LatestIndexSnapshot 读取最近一份快照；没有快照时返回 nil。
func (m *Model) LatestIndexSnapshot(ctx context.Context, projectID string) (*IndexSnapshot, error) {
	var row IndexSnapshot
	err := rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
		return tx.Where("project_id = ?", projectID).
			Order("report_date DESC, observed_at DESC, id DESC").First(&row).Error
	})
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &row, nil
}

// IndexURLCount 统计快照下已保存的 URL 证据数量。
func (m *Model) IndexURLCount(ctx context.Context, projectID string, snapshotID int64) (int64, error) {
	var count int64
	err := rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
		return tx.Model(&IndexURL{}).Where("project_id = ? AND snapshot_id = ?", projectID, snapshotID).
			Count(&count).Error
	})
	return count, err
}

// IndexURLs 分页读取某原因下的 URL 证据。
func (m *Model) IndexURLs(ctx context.Context, projectID string, snapshotID int64,
	reason string, offset, limit int) ([]IndexURL, int64, error) {
	var rows []IndexURL
	var total int64
	err := rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
		query := tx.Model(&IndexURL{}).Where("project_id = ? AND snapshot_id = ?", projectID, snapshotID)
		if reason != "" {
			query = query.Where("reason = ?", reason)
		}
		if err := query.Count(&total).Error; err != nil {
			return err
		}
		if total == 0 {
			return nil
		}
		pageQuery := tx.Where("project_id = ? AND snapshot_id = ?", projectID, snapshotID)
		if reason != "" {
			pageQuery = pageQuery.Where("reason = ?", reason)
		}
		return pageQuery.Order("reason ASC, url ASC").Offset(offset).Limit(limit).Find(&rows).Error
	})
	return rows, total, err
}

// ReplaceSitemap 在一个工程事务里覆盖 Sitemap URL 并追加同步批次。
func (m *Model) ReplaceSitemap(ctx context.Context, projectID string, sync *SitemapSync, urls []SitemapURL) error {
	return rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
		if err := tx.Where("project_id = ?", projectID).Delete(&SitemapURL{}).Error; err != nil {
			return err
		}
		for i := range urls {
			urls[i].ProjectID = projectID
			urls[i].ObservedAt = sync.ObservedAt
		}
		if len(urls) > 0 {
			if err := tx.CreateInBatches(urls, 500).Error; err != nil {
				return err
			}
		}
		sync.ProjectID = projectID
		sync.URLCount = len(urls)
		return tx.Create(sync).Error
	})
}

// LatestSitemapSync 读取最近一次 Sitemap 同步批次。
func (m *Model) LatestSitemapSync(ctx context.Context, projectID string) (*SitemapSync, error) {
	var row SitemapSync
	err := rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
		return tx.Where("project_id = ?", projectID).
			Order("observed_at DESC, id DESC").First(&row).Error
	})
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &row, nil
}

// SitemapURLs 读取最近的 Sitemap URL 列表。
func (m *Model) SitemapURLs(ctx context.Context, projectID string, limit int) ([]SitemapURL, error) {
	var rows []SitemapURL
	err := rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
		return tx.Where("project_id = ?", projectID).
			Order("url ASC").Limit(limit).Find(&rows).Error
	})
	return rows, err
}

// AddSitemapSync 追加一条 Sitemap 同步批次，不改动已有 URL。
func (m *Model) AddSitemapSync(ctx context.Context, projectID string, sync *SitemapSync) error {
	return rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
		sync.ProjectID = projectID
		return tx.Create(sync).Error
	})
}

// SitemapURLCount 统计当前保留的 Sitemap URL 数量。
func (m *Model) SitemapURLCount(ctx context.Context, projectID string) (int64, error) {
	var count int64
	err := rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
		return tx.Model(&SitemapURL{}).Where("project_id = ?", projectID).Count(&count).Error
	})
	return count, err
}
