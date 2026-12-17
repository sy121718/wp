package productmodel

import (
	"context"
	"time"

	"gorm.io/gorm"

	"go_wp/pkg/rls"
)

// L10nCategoryRow 是翻译中心分类列表的一行只读投影。
type L10nCategoryRow struct {
	ID        string    `gorm:"column:id"`
	Title     string    `gorm:"column:title"`
	Path      string    `gorm:"column:path"`
	UpdatedAt time.Time `gorm:"column:update_time"`
}

// EntityID 实现 l10ncontract.EntityRow。
func (r L10nCategoryRow) EntityID() string { return r.ID }

// EntityTitle 实现 l10ncontract.EntityRow。
func (r L10nCategoryRow) EntityTitle() string { return r.Title }

// EntityPath 实现 l10ncontract.EntityRow。
func (r L10nCategoryRow) EntityPath() string { return r.Path }

// EntityUpdatedAt 实现 l10ncontract.EntityRow。
func (r L10nCategoryRow) EntityUpdatedAt() time.Time { return r.UpdatedAt }

// ListL10nCategoryEntities 分页列举可翻译商品分类。
func (m *Model) ListL10nCategoryEntities(ctx context.Context, projectID, keyword string, limit, offset int) (rows []L10nCategoryRow, total int64, err error) {
	err = rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
		q := tx.Table("product_categories").Where("project_id = ?", projectID)
		if keyword != "" {
			q = q.Where("(name ILIKE ? OR slug ILIKE ?)", "%"+keyword+"%", "%"+keyword+"%")
		}
		if cerr := q.Count(&total).Error; cerr != nil {
			return cerr
		}
		return q.Select("id, name AS title, slug AS path, update_time").
			Order("update_time DESC, id DESC").Limit(limit).Offset(offset).Scan(&rows).Error
	})
	return rows, total, err
}
