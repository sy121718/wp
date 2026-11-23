package seomodel

import (
	"context"
	"crypto/sha256"
	"database/sql/driver"
	"encoding/hex"
	"errors"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	json "go_wp/pkg/jsonx"
	"go_wp/pkg/rls"
)

// RawJSON 是 jsonb 列的原样读写形状（数组/对象都允许）。
type RawJSON []byte

func (r RawJSON) Value() (driver.Value, error) {
	if len(r) == 0 {
		return nil, nil
	}
	return []byte(r), nil
}

func (r *RawJSON) Scan(value any) error {
	if value == nil {
		*r = nil
		return nil
	}
	switch v := value.(type) {
	case []byte:
		*r = append((*r)[:0], v...)
	case string:
		*r = append((*r)[:0], v...)
	default:
		return errors.New("RawJSON Scan: 类型不是 []byte/string")
	}
	return nil
}

// Collection 是一次采集批次。
type Collection struct {
	ID         int64     `gorm:"column:id;primaryKey"`
	ProjectID  string    `gorm:"column:project_id"`
	Provider   string    `gorm:"column:provider"`
	Kind       string    `gorm:"column:kind"`
	Source     string    `gorm:"column:source"`
	Status     string    `gorm:"column:status"`
	RangeStart time.Time `gorm:"column:range_start"`
	RangeEnd   time.Time `gorm:"column:range_end"`
	Dimensions RawJSON   `gorm:"column:dimensions;type:jsonb"`
	Warnings   RawJSON   `gorm:"column:warnings;type:jsonb"`
	ObservedAt time.Time `gorm:"column:observed_at"`
	RowCount   int       `gorm:"column:row_count"`
	CreateTime time.Time `gorm:"column:create_time;autoCreateTime"`
	UpdateTime time.Time `gorm:"column:update_time;autoUpdateTime"`
}

func (Collection) TableName() string { return "seo_collections" }

// GSCRow 是 Search Console 结构化行。
type GSCRow struct {
	ID           int64    `gorm:"column:id;primaryKey"`
	ProjectID    string   `gorm:"column:project_id"`
	CollectionID int64    `gorm:"column:collection_id"`
	RowIndex     int      `gorm:"column:row_index"`
	SearchType   string   `gorm:"column:search_type"`
	DataState    string   `gorm:"column:data_state"`
	Query        *string  `gorm:"column:query"`
	Page         *string  `gorm:"column:page"`
	Country      *string  `gorm:"column:country"`
	Device       *string  `gorm:"column:device"`
	Appearance   *string  `gorm:"column:appearance"`
	Clicks       *float64 `gorm:"column:clicks"`
	Impressions  *float64 `gorm:"column:impressions"`
	CTR          *float64 `gorm:"column:ctr"`
	Position     *float64 `gorm:"column:position"`
	Dimensions   RawJSON  `gorm:"column:dimensions;type:jsonb"`
	Keys         RawJSON  `gorm:"column:keys;type:jsonb"`
}

func (GSCRow) TableName() string { return "seo_gsc_rows" }

// GA4Row 是 GA4 报表行。
type GA4Row struct {
	ID           int64   `gorm:"column:id;primaryKey"`
	ProjectID    string  `gorm:"column:project_id"`
	CollectionID int64   `gorm:"column:collection_id"`
	RowIndex     int     `gorm:"column:row_index"`
	PropertyID   string  `gorm:"column:property_id"`
	Dimensions   RawJSON `gorm:"column:dimensions;type:jsonb"`
	Metrics      RawJSON `gorm:"column:metrics;type:jsonb"`
	Metadata     RawJSON `gorm:"column:metadata;type:jsonb"`
}

func (GA4Row) TableName() string { return "seo_ga4_rows" }

// RawArtifact 是提供方原始响应。
type RawArtifact struct {
	ID           int64     `gorm:"column:id;primaryKey"`
	ProjectID    string    `gorm:"column:project_id"`
	CollectionID int64     `gorm:"column:collection_id"`
	SHA256       string    `gorm:"column:sha256"`
	Body         RawJSON   `gorm:"column:body;type:jsonb"`
	ObservedAt   time.Time `gorm:"column:observed_at"`
}

func (RawArtifact) TableName() string { return "seo_raw_artifacts" }

// DailyMetric 是某天的一个指标值。
type DailyMetric struct {
	ProjectID string    `gorm:"column:project_id"`
	Provider  string    `gorm:"column:provider"`
	Day       time.Time `gorm:"column:day"`
	Metric    string    `gorm:"column:metric"`
	Value     float64   `gorm:"column:value"`
}

func (DailyMetric) TableName() string { return "seo_daily_metrics" }

// ReplaceCollection 在一个工程事务里覆盖同范围批次及其行与原始响应。
func (m *Model) ReplaceCollection(ctx context.Context, projectID string, c *Collection,
	gscRows []GSCRow, ga4Rows []GA4Row, raw []byte) error {
	return rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
		var existing Collection
		err := tx.Where("project_id = ? AND provider = ? AND kind = ? AND range_start = ? AND range_end = ?",
			projectID, c.Provider, c.Kind, c.RangeStart, c.RangeEnd).First(&existing).Error
		switch {
		case err == nil:
			c.ID = existing.ID
			if err := tx.Model(&Collection{}).Where("id = ?", c.ID).Updates(map[string]any{
				"source": c.Source, "status": c.Status, "dimensions": c.Dimensions,
				"warnings": c.Warnings, "observed_at": c.ObservedAt,
				"row_count": c.RowCount, "update_time": time.Now(),
			}).Error; err != nil {
				return err
			}
			if err := tx.Where("project_id = ? AND collection_id = ?", projectID, c.ID).Delete(&GSCRow{}).Error; err != nil {
				return err
			}
			if err := tx.Where("project_id = ? AND collection_id = ?", projectID, c.ID).Delete(&GA4Row{}).Error; err != nil {
				return err
			}
			if err := tx.Where("project_id = ? AND collection_id = ?", projectID, c.ID).Delete(&RawArtifact{}).Error; err != nil {
				return err
			}
		case errors.Is(err, gorm.ErrRecordNotFound):
			if err := tx.Create(c).Error; err != nil {
				return err
			}
		default:
			return err
		}

		for i := range gscRows {
			gscRows[i].ProjectID = projectID
			gscRows[i].CollectionID = c.ID
		}
		if len(gscRows) > 0 {
			if err := tx.CreateInBatches(gscRows, 500).Error; err != nil {
				return err
			}
		}
		for i := range ga4Rows {
			ga4Rows[i].ProjectID = projectID
			ga4Rows[i].CollectionID = c.ID
		}
		if len(ga4Rows) > 0 {
			if err := tx.CreateInBatches(ga4Rows, 500).Error; err != nil {
				return err
			}
		}
		if len(raw) > 0 && json.Valid(raw) {
			body := append(RawJSON(nil), raw...)
			sum := sha256.Sum256(raw)
			return tx.Create(&RawArtifact{
				ProjectID: projectID, CollectionID: c.ID,
				SHA256: hex.EncodeToString(sum[:]), Body: body, ObservedAt: c.ObservedAt,
			}).Error
		}
		return nil
	})
}

// UpsertDailyMetrics 在工程作用域内按 (project, provider, day, metric) 覆盖写入。
func (m *Model) UpsertDailyMetrics(ctx context.Context, projectID string, rows []DailyMetric) error {
	if len(rows) == 0 {
		return nil
	}
	return rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
		for i := range rows {
			rows[i].ProjectID = projectID
		}
		return tx.Clauses(clause.OnConflict{
			Columns:   []clause.Column{{Name: "project_id"}, {Name: "provider"}, {Name: "day"}, {Name: "metric"}},
			DoUpdates: clause.AssignmentColumns([]string{"value"}),
		}).CreateInBatches(rows, 500).Error
	})
}

// DailyMetrics 读取区间内的每日指标。
func (m *Model) DailyMetrics(ctx context.Context, projectID, provider string, from, to time.Time) ([]DailyMetric, error) {
	var rows []DailyMetric
	err := rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
		return tx.Where("project_id = ? AND provider = ? AND day >= ? AND day <= ?",
			projectID, provider, from, to).Order("day ASC, metric ASC").Find(&rows).Error
	})
	return rows, err
}

// LatestCollection 读取某类最新批次。
func (m *Model) LatestCollection(ctx context.Context, projectID, provider, kind string) (*Collection, error) {
	var row Collection
	err := rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
		return tx.Where("project_id = ? AND provider = ? AND kind = ?", projectID, provider, kind).
			Order("range_end DESC, observed_at DESC, id DESC").First(&row).Error
	})
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &row, nil
}

// GSCRows 读取批次行。
func (m *Model) GSCRows(ctx context.Context, projectID string, collectionID int64) ([]GSCRow, error) {
	var rows []GSCRow
	err := rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
		return tx.Where("project_id = ? AND collection_id = ?", projectID, collectionID).
			Order("row_index ASC").Find(&rows).Error
	})
	return rows, err
}

// GA4Rows 读取批次行。
func (m *Model) GA4Rows(ctx context.Context, projectID string, collectionID int64) ([]GA4Row, error) {
	var rows []GA4Row
	err := rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
		return tx.Where("project_id = ? AND collection_id = ?", projectID, collectionID).
			Order("row_index ASC").Find(&rows).Error
	})
	return rows, err
}

// UpdateBindingSync 更新工程绑定的同步状态。
func (m *Model) UpdateBindingSync(ctx context.Context, projectID, provider, status, errMsg string, at time.Time) error {
	return rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
		return tx.Model(&Binding{}).
			Where("project_id = ? AND provider = ?", projectID, provider).
			Updates(map[string]any{
				"sync_status": status, "sync_error": errMsg, "last_sync_at": at,
				"update_time": time.Now(),
			}).Error
	})
}
