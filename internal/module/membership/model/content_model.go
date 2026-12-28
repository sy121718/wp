package membershipmodel

import (
	"context"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type Content struct {
	ID        string    `gorm:"column:id;primaryKey"`
	ProjectID string    `gorm:"column:project_id"`
	SiteID    string    `gorm:"column:site_id"`
	Title     string    `gorm:"column:title"`
	Body      string    `gorm:"column:body"`
	ProductID *string   `gorm:"column:product_id"`
	TierID    *int64    `gorm:"column:tier_id"`
	Enabled   bool      `gorm:"column:enabled"`
	DelayDays int       `gorm:"column:delay_days"`
	ValidDays int       `gorm:"column:valid_days"`
	Revision  int64     `gorm:"column:revision"`
	UpdatedAt time.Time `gorm:"column:updated_at"`
}

func (Content) TableName() string { return "membership_contents" }

func contentScope(ctx context.Context, tx *gorm.DB, project, site string, live bool) *gorm.DB {
	q := tx.WithContext(ctx).Model(&Content{}).Where("project_id=? AND site_id=?", project, site)
	if live {
		q = q.Where("enabled")
	}
	return q
}

func (m *Model) CountContentTx(ctx context.Context, tx *gorm.DB, project, site string, live bool) (int64, error) {
	var n int64
	err := contentScope(ctx, tx, project, site, live).Count(&n).Error
	return n, err
}

func (m *Model) ListContentTx(ctx context.Context, tx *gorm.DB, project, site string, live bool, offset, limit int) ([]Content, error) {
	var rows []Content
	err := contentScope(ctx, tx, project, site, live).Omit("body").Order("updated_at DESC,id").Offset(offset).Limit(limit).Find(&rows).Error
	return rows, err
}

func (m *Model) GetContentTx(ctx context.Context, tx *gorm.DB, project, site, id string, revision int64) (Content, error) {
	var row Content
	q := contentScope(ctx, tx, project, site, revision > 0).Where("id=?", id)
	if revision > 0 {
		q = q.Where("revision=?", revision)
	}
	err := q.Take(&row).Error
	return row, err
}

func (m *Model) CreateContentTx(ctx context.Context, tx *gorm.DB, row *Content) (bool, error) {
	result := tx.WithContext(ctx).Clauses(clause.OnConflict{DoNothing: true}).Create(row)
	return result.RowsAffected == 1, result.Error
}

func (m *Model) ReplaceContentTx(ctx context.Context, tx *gorm.DB, row *Content, previous int64) (bool, error) {
	result := contentScope(ctx, tx, row.ProjectID, row.SiteID, false).Where("id=? AND revision=?", row.ID, previous).
		Select("title", "body", "product_id", "tier_id", "delay_days", "valid_days", "enabled", "revision", "updated_at").Updates(row)
	return result.RowsAffected == 1, result.Error
}
