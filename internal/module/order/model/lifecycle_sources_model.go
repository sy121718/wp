package model

import (
	"context"
	"time"

	"go_wp/pkg/rls"
	"gorm.io/gorm"
)

type LifecycleSourceItem struct {
	OrderID, ItemID                           uint64
	OrderNo, ProductName, VariantID, Currency string
	Quantity                                  int
	LineTotal                                 int64
}

func (m *OrderModel) ListLifecycleSourceItems(ctx context.Context, project, site string, user uint64) ([]LifecycleSourceItem, error) {
	rows := []LifecycleSourceItem{}
	err := rls.InProjectScope(ctx, m.db, project, func(tx *gorm.DB) error {
		return tx.Table("orders AS o").Joins("JOIN order_benefit_facts AS b ON b.order_id = o.id AND b.project_id = o.project_id").Joins("JOIN order_items AS i ON i.order_id = o.id").Select("o.id AS order_id,i.id AS item_id,o.order_no,i.product_name,i.variant_id,o.currency,i.quantity,i.line_total").Where("o.project_id = ? AND o.source_site_id = ? AND b.authenticated_user_id = ? AND b.source_site_id = ? AND o.status IN ? AND i.is_reship = false", project, site, user, site, []string{"paid", "ready_to_ship", "partial_shipped", "shipped", "completed"}).Order("o.id DESC,i.id").Limit(100).Scan(&rows).Error
	})
	return rows, err
}

type LifecycleStatus struct {
	SiteID          string
	ID              uint64
	Status          string
	Total, Refunded int64
	PaidAt          *time.Time
}

func (m *OrderModel) LifecycleStatuses(ctx context.Context, project, site string, ids []uint64) ([]LifecycleStatus, error) {
	rows := []LifecycleStatus{}
	if len(ids) == 0 {
		return rows, nil
	}
	err := rls.InProjectScope(ctx, m.db, project, func(tx *gorm.DB) error {
		q := tx.Table("order_benefit_facts").Select("order_id AS id,source_site_id AS site_id,status,total,refunded,paid_at").Where("project_id = ? AND order_id IN ?", project, ids)
		if site != "" {
			q = q.Where("source_site_id = ?", site)
		}
		return q.Find(&rows).Error
	})
	return rows, err
}
