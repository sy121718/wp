package purchasemodel

import (
	"context"
	"go_wp/pkg/database"

	"gorm.io/gorm"

	"go_wp/pkg/rls"
)

type Model struct {
	db *gorm.DB
}

func NewModel(db *gorm.DB) *Model { return &Model{db: db} }

func (m *Model) Transaction(ctx context.Context, fn func(tx *gorm.DB) error) error {
	_, err := database.WithTx(ctx, m.db, func(tx *gorm.DB) (struct{}, error) {
		return struct{}{}, fn(tx)
	})
	return err
}

// ProjectTransaction 在同一工程的 RLS 事务中执行锁定与写入。
func (m *Model) ProjectTransaction(ctx context.Context, projectID string, fn func(tx *gorm.DB) error) error {
	return rls.InProjectScope(ctx, m.db, projectID, fn)
}

// CountOrderAttachments 统计某采购单关联的收货、账单、付款与退货单上的去重凭证附件数。
func (m *Model) CountOrderAttachments(ctx context.Context, projectID, orderID string) (int, error) {
	var count int64
	err := rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
		const q = `
SELECT COUNT(*) FROM (
	SELECT elem FROM inventory_purchase_receipts, jsonb_array_elements_text(attachment_ids) AS elem
	WHERE project_id = ? AND order_id = ?
	UNION
	SELECT elem FROM inventory_purchase_returns, jsonb_array_elements_text(attachment_ids) AS elem
	WHERE project_id = ? AND order_id = ?
	UNION
	SELECT elem FROM inventory_purchase_bills, jsonb_array_elements_text(attachment_ids) AS elem
	WHERE project_id = ? AND is_reversal = FALSE AND order_ids @> jsonb_build_array(?::text)
	UNION
	SELECT elem FROM inventory_purchase_payments, jsonb_array_elements_text(attachment_ids) AS elem
	WHERE project_id = ? AND is_reversal = FALSE AND order_ids @> jsonb_build_array(?::text)
) AS att`
		return tx.WithContext(ctx).Raw(q,
			projectID, orderID,
			projectID, orderID,
			projectID, orderID,
			projectID, orderID,
		).Scan(&count).Error
	})
	return int(count), err
}
