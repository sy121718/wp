package contentmodel

import (
	"context"
	l10ncontract "go_wp/internal/module/l10n/contract"
	"go_wp/pkg/pagination"

	"gorm.io/gorm"

	"go_wp/pkg/rls"
)

// ListL10nEntities 分页列举本模块可翻译实体。
func (m *Model) ListL10nEntities(ctx context.Context, projectID, keyword string, resolve pagination.Range) (rows []l10ncontract.EntitySummary, total int64, err error) {
	err = rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
		q := tx.Table("contents").Where("project_id = ? AND entity_type = 'article'", projectID)
		if keyword != "" {
			q = q.Where("(title ILIKE ? OR slug ILIKE ?)", "%"+keyword+"%", "%"+keyword+"%")
		}
		if cerr := q.Count(&total).Error; cerr != nil {
			return cerr
		}
		offset, limit := resolve(total)
		return q.Select("id, COALESCE(title, '') AS title, slug AS path, update_time AS updated_at").
			Order("update_time DESC, id DESC").Limit(limit).Offset(offset).Scan(&rows).Error
	})
	return rows, total, err
}
