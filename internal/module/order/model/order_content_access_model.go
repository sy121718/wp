package model

import (
	"context"
	"time"

	"gorm.io/gorm"
)

type ContentPurchase struct {
	ProductID string
	PaidAt    time.Time
}

// ContentPurchasesTx 必须以登录下单事实为准。匿名订单按邮箱关联的 user_id 不能证明购买人身份。
// 退款不一定可按行归属，任一生效退款均使该笔订单退出授予来源。
func (m *OrderModel) ContentPurchasesTx(ctx context.Context, tx *gorm.DB, project, site string, user uint64, consumer int64, products []string, statuses []string, asOf time.Time) ([]ContentPurchase, error) {
	var rows []ContentPurchase
	err := tx.WithContext(ctx).Table("order_benefit_facts AS f").
		Select("DISTINCT i.product_id,f.paid_at").
		Joins("JOIN orders o ON o.id=f.order_id AND o.project_id=f.project_id AND o.source_site_id=f.source_site_id").
		Joins("JOIN order_items i ON i.order_id=f.order_id").
		Where("f.project_id=? AND f.source_site_id=? AND f.authenticated_user_id=?", project, site, user).
		Where("o.status IN ? AND f.status IN ? AND o.paid_at=f.paid_at AND f.paid_at<=?", statuses, statuses, asOf).
		Where("f.consumer_mask & ? <> 0", consumer).
		Where("f.refunded=0 AND o.refund_total=0 AND f.total>0 AND f.basis>0").
		Where("i.product_id IN ? AND i.parent_item_id IS NULL AND NOT i.is_reship AND i.quantity>0 AND i.line_total>0", products).Scan(&rows).Error
	return rows, err
}
