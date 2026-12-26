package productmodel

import (
	"context"
	l10ncontract "go_wp/internal/module/l10n/contract"
	"go_wp/pkg/pagination"

	"gorm.io/gorm"

	"go_wp/pkg/rls"
)

// ListL10nCategoryEntities 分页列举可翻译商品分类。
func (m *Model) ListL10nCategoryEntities(ctx context.Context, projectID, keyword string, resolve pagination.Range) (rows []l10ncontract.EntitySummary, total int64, err error) {
	err = rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
		q := tx.Table("product_categories").Where("project_id = ?", projectID)
		if keyword != "" {
			q = q.Where("(name ILIKE ? OR slug ILIKE ?)", "%"+keyword+"%", "%"+keyword+"%")
		}
		if cerr := q.Count(&total).Error; cerr != nil {
			return cerr
		}
		offset, limit := resolve(total)
		return q.Select("id, name AS title, slug AS path, update_time AS updated_at").
			Order("update_time DESC, id DESC").Limit(limit).Offset(offset).Scan(&rows).Error
	})
	return rows, total, err
}
