package pagemodel

import (
	"context"
	l10ncontract "go_wp/internal/module/l10n/contract"
	"go_wp/pkg/pagination"

	"gorm.io/gorm"

	"go_wp/pkg/rls"
)

// ListL10nEntities 分页列举可翻译页面：标题取主语言路径（页面没有独立标题列）。
func (m *Model) ListL10nEntities(ctx context.Context, projectID, keyword string, resolve pagination.Range) (rows []l10ncontract.EntitySummary, total int64, err error) {
	err = rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
		q := tx.Table("pages").Where("project_id = ? AND deleted_at IS NULL", projectID)
		if keyword != "" {
			q = q.Where("(draft_path ILIKE ? OR active_path ILIKE ?)", "%"+keyword+"%", "%"+keyword+"%")
		}
		if cerr := q.Count(&total).Error; cerr != nil {
			return cerr
		}
		offset, limit := resolve(total)
		return q.Select("id, COALESCE(NULLIF(active_path, ''), draft_path) AS title, draft_path AS path, update_time AS updated_at").
			Order("update_time DESC, id DESC").Limit(limit).Offset(offset).Scan(&rows).Error
	})
	return rows, total, err
}
