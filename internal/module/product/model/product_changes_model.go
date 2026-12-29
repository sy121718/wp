package productmodel

import (
	"context"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"go_wp/pkg/editlog"
	"go_wp/pkg/rls"
)

// 编辑统计和历史是商品私有列，不参与商品实体的通用读取与保存。
func (m *Model) AppendEditsTx(ctx context.Context, tx *gorm.DB, projectID string, entries map[string]editlog.Entry) error {
	return editlog.AppendTx(ctx, tx.Model(&ProductEntity{}), projectID, entries)
}

func (m *Model) ProductChanges(ctx context.Context, projectID, id string, page int) (*editlog.History, error) {
	var result *editlog.History
	err := rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
		var err error
		result, err = editlog.Load(ctx, tx.Model(&ProductEntity{}), projectID, id, page, false)
		return err
	})
	return result, err
}

func descriptionBlockProducts(tx *gorm.DB, projectID, blockID string) *gorm.DB {
	return tx.Model(&ProductEntity{}).
		Where("project_id = ? AND description->>'visualBlockId' IS NOT NULL AND description->>'visualBlockId' = ?", projectID, blockID).
		Order("id")
}

func (m *Model) DescriptionBlockIDsForUpdateTx(ctx context.Context, tx *gorm.DB, projectID, blockID string) ([]string, error) {
	var ids []string
	err := descriptionBlockProducts(tx.WithContext(ctx), projectID, blockID).
		Clauses(clause.Locking{Strength: "UPDATE"}).Pluck("id", &ids).Error
	return ids, err
}
