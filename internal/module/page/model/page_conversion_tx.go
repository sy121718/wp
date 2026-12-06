package pagemodel

import (
	"context"
	"go_wp/pkg/rls"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

func (m *Model) LockDraftTx(ctx context.Context, tx *gorm.DB, projectID, id string) (*PageEntity, error) {
	if err := rls.ScopeTx(tx, projectID); err != nil {
		return nil, err
	}
	var row PageEntity
	err := tx.WithContext(ctx).Clauses(clause.Locking{Strength: "UPDATE"}).
		Where("id = ? AND project_id = ? AND deleted_at IS NULL", id, projectID).Take(&row).Error
	return &row, err
}

// ListDraftsByIDsTx 在调用方事务内一次性读取多页草稿，消除翻译中心循环 N+1。
func (m *Model) ListDraftsByIDsTx(ctx context.Context, tx *gorm.DB, projectID string, ids []string) ([]*PageEntity, error) {
	if len(ids) == 0 {
		return nil, nil
	}
	if err := rls.ScopeTx(tx, projectID); err != nil {
		return nil, err
	}
	var rows []*PageEntity
	err := tx.WithContext(ctx).
		Select("id, project_id, draft_path, draft_document").
		Where("project_id = ? AND deleted_at IS NULL AND id IN ?", projectID, ids).
		Find(&rows).Error
	return rows, err
}
