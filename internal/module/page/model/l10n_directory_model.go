package pagemodel

import (
	"context"
	"time"

	"gorm.io/gorm"

	"go_wp/pkg/rls"
)

// L10nEntityRow 是翻译中心列表的一行实体事实（本模块表的只读投影）。
type L10nEntityRow struct {
	ID        string    `gorm:"column:id"`
	Title     string    `gorm:"column:title"`
	Path      string    `gorm:"column:path"`
	UpdatedAt time.Time `gorm:"column:update_time"`
}

// EntityID 实现 l10ncontract.EntityRow。
func (r L10nEntityRow) EntityID() string { return r.ID }

// EntityTitle 实现 l10ncontract.EntityRow。
func (r L10nEntityRow) EntityTitle() string { return r.Title }

// EntityPath 实现 l10ncontract.EntityRow。
func (r L10nEntityRow) EntityPath() string { return r.Path }

// EntityUpdatedAt 实现 l10ncontract.EntityRow。
func (r L10nEntityRow) EntityUpdatedAt() time.Time { return r.UpdatedAt }

// ListL10nEntities 分页列举可翻译页面：标题取主语言路径（页面没有独立标题列）。
func (m *Model) ListL10nEntities(ctx context.Context, projectID, keyword string, limit, offset int) (rows []L10nEntityRow, total int64, err error) {
	err = rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
		q := tx.Table("pages").Where("project_id = ? AND deleted_at IS NULL", projectID)
		if keyword != "" {
			q = q.Where("(draft_path ILIKE ? OR active_path ILIKE ?)", "%"+keyword+"%", "%"+keyword+"%")
		}
		if cerr := q.Count(&total).Error; cerr != nil {
			return cerr
		}
		return q.Select("id, COALESCE(NULLIF(active_path, ''), draft_path) AS title, draft_path AS path, update_time").
			Order("update_time DESC, id DESC").Limit(limit).Offset(offset).Scan(&rows).Error
	})
	return rows, total, err
}
