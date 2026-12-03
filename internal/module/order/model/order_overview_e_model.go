package model

import (
	"context"
	"strings"
	"time"

	"gorm.io/gorm"

	"go_wp/pkg/rls"
)

// 阶段 E：订单概览 / 商品概览的聚合。
// 口径纪律：已结算（已完结且有冻结利润）与预估（未完结）分两组，**绝不相加**；
// 成本回读自仓库出库单快照（orders.cost_total），订单模块不直查库存表。

// OrderOverviewRow 是概览里按订单聚合的一行（供订单服务组装概览页）。
type OrderOverviewRow struct {
	OrderID          uint64    `gorm:"column:order_id"`
	OrderNo          string    `gorm:"column:order_no"`
	Status           string    `gorm:"column:status"`
	PaymentMethod    string    `gorm:"column:payment_method"`
	CreatedVia       string    `gorm:"column:created_via"`
	Total            int64     `gorm:"column:total"`
	CustomerShipping int64     `gorm:"column:customer_shipping_fee"`
	RefundTotal      int64     `gorm:"column:refund_total"`
	CostTotal        int64     `gorm:"column:cost_total"`
	ShipCostTotal    int64     `gorm:"column:ship_cost_total"`
	FeeTotal         int64     `gorm:"column:fee_total"`
	ProfitAmount     int64     `gorm:"column:profit_amount"`
	Frozen           bool      `gorm:"column:frozen"`
	CreateTime       time.Time `gorm:"column:create_time"`
}

// orderOverviewSettled 是「已结算」口径：已完结且已冻结利润。
func orderOverviewSettled(q *gorm.DB, projectID string, from, to time.Time) *gorm.DB {
	return q.Where("o.project_id = ? AND o.status = ?", projectID, OrderStatusCompleted).
		Where("o.frozen_at IS NOT NULL").
		Where("o.create_time >= ? AND o.create_time < ?", from, to)
}

// orderOverviewOpen 是「预估」口径：已付款 / 已发货但未完结。
func orderOverviewOpen(q *gorm.DB, projectID string, from, to time.Time) *gorm.DB {
	return q.Where("o.project_id = ? AND o.status IN ?", projectID, []string{
		OrderStatusPaid, OrderStatusShipped,
		OrderStatusReadyToShip, OrderStatusPartialShipped, OrderStatusReshipping,
	}).
		Where("o.create_time >= ? AND o.create_time < ?", from, to)
}

const orderOverviewOrderSelect = `o.id AS order_id, o.order_no, o.status, o.payment_method, o.created_via,
       o.total, o.customer_shipping_fee, o.refund_total, o.cost_total, o.ship_cost_total, o.fee_total,
       o.profit_amount, (o.frozen_at IS NOT NULL) AS frozen, o.create_time`

// OverviewOrders 取一组订单行（已结算 / 预估各一档），供概览页在内存中汇总而不逐单回查。
func (m *OrderModel) OverviewOrders(ctx context.Context, projectID string, from, to time.Time, settled bool,
	limit int) ([]*OrderOverviewRow, error) {
	if strings.TrimSpace(projectID) == "" {
		return nil, ErrProjectRequired
	}
	if from.IsZero() || to.IsZero() {
		return nil, ErrRangeRequired
	}
	if limit <= 0 || limit > 2000 {
		limit = 2000
	}
	out := make([]*OrderOverviewRow, 0, 64)
	err := rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
		q := tx.Table(OrderEntity{}.TableName() + " AS o").Select(orderOverviewOrderSelect)
		if settled {
			q = orderOverviewSettled(q, projectID, from, to)
		} else {
			q = orderOverviewOpen(q, projectID, from, to)
		}
		return q.Order("o.id DESC").Limit(limit).Scan(&out).Error
	})
	return out, err
}

// OverviewOrdersByID 取指定订单行（亏损 / 待完结清单点入用）。
func (m *OrderModel) OverviewOrdersByID(ctx context.Context, projectID string, ids []uint64) ([]*OrderOverviewRow, error) {
	out := make([]*OrderOverviewRow, 0, len(ids))
	if len(ids) == 0 {
		return out, nil
	}
	err := rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
		return tx.Table(OrderEntity{}.TableName() + " AS o").Select(orderOverviewOrderSelect).
			Where("o.project_id = ? AND o.id IN ?", projectID, ids).Scan(&out).Error
	})
	return out, err
}

// ProductSalesRow 是按商品聚合的一行：销量、销售额与毛利（退货件数另查）。
type ProductSalesRow struct {
	ProductID   string `gorm:"column:product_id"`
	ProductName string `gorm:"column:product_name"`
	Units       int64  `gorm:"column:units"`
	Sales       int64  `gorm:"column:sales"`
	Profit      int64  `gorm:"column:profit"`
}

// ProductSalesByRange 按商品（product_id）聚合销量、销售额与毛利。
// 毛利只取**已完结且已冻结**订单的 profit_amount，按本商品行销售额占订单销售额的比例分摊
// （与利润瀑布同源，未完结订单的预估利润不计入毛利排行）。
func (m *OrderModel) ProductSalesByRange(ctx context.Context, projectID string, from, to time.Time,
	limit int) ([]*ProductSalesRow, error) {
	if strings.TrimSpace(projectID) == "" {
		return nil, ErrProjectRequired
	}
	if from.IsZero() || to.IsZero() {
		return nil, ErrRangeRequired
	}
	if limit <= 0 || limit > 500 {
		limit = 200
	}
	out := make([]*ProductSalesRow, 0, 32)
	err := rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
		// 毛利分摊：仅已完结且冻结的订单参与；按行销售额占订单销售额比例分摊冻结利润。
		return orderItemScope(orderSalesItemsJoin(tx), projectID, from, to).
			Select(`i.product_id, MAX(i.product_name) AS product_name,
				COALESCE(SUM(i.quantity),0) AS units, COALESCE(SUM(i.line_total),0) AS sales,
				COALESCE(SUM(
					CASE WHEN o.status = ? AND o.frozen_at IS NOT NULL AND o.subtotal > 0
						THEN o.profit_amount * i.line_total / o.subtotal ELSE 0 END
				),0) AS profit`, OrderStatusCompleted).
			Group("i.product_id").
			Order("sales DESC").Limit(limit).Scan(&out).Error
	})
	return out, err
}

// ReturnedUnitsByProduct 统计区间内已收货退货件数（按商品）。
func (m *OrderModel) ReturnedUnitsByProduct(ctx context.Context, projectID string, from, to time.Time) (map[string]int64, error) {
	out := map[string]int64{}
	err := rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
		var rows []struct {
			ProductID string `gorm:"column:product_id"`
			Qty       int64  `gorm:"column:qty"`
		}
		if serr := tx.Table(ReturnItemEntity{}.TableName()+" AS ri").
			Joins("JOIN "+ReturnEntity{}.TableName()+" AS r ON r.id = ri.return_id").
			Where("r.project_id = ? AND r.status IN ?", projectID, ReturnedStatuses).
			Where("r.create_time >= ? AND r.create_time < ?", from, to).
			Select("ri.product_id, COALESCE(SUM(ri.received_quantity),0) AS qty").
			Group("ri.product_id").Scan(&rows).Error; serr != nil {
			return serr
		}
		for _, r := range rows {
			out[r.ProductID] = r.Qty
		}
		return nil
	})
	return out, err
}
