package model

import (
	"context"
	"time"

	"gorm.io/gorm"

	"go_wp/pkg/rls"
)

// SettlementBucketRow 是一个周期的冻结订单汇总。
type SettlementBucketRow struct {
	Bucket       time.Time
	Orders       int64
	Revenue      int64
	OutboundCost int64
	ShippingCost int64
	Fees         int64
	Profit       int64
	Adjustments  int64
}

const settlementRevenue = "(CASE WHEN o.fx_rate > 0 THEN ROUND((o.total::numeric + o.customer_shipping_fee) * o.fx_rate) ELSE o.total::numeric + o.customer_shipping_fee END - o.refund_total)"

// SettlementBuckets 按完成时刻统计冻结订单，按记账日独立统计售后调整。
func (m *OrderModel) SettlementBuckets(ctx context.Context, projectID, status, grain string, from, to time.Time,
	f OrderOverviewFilter) ([]SettlementBucketRow, []SettlementBucketRow, error) {
	var settlements, adjustments []SettlementBucketRow
	err := rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
		const fields = `date_trunc(?, o.completed_at AT TIME ZONE 'UTC') AT TIME ZONE 'UTC' AS bucket, COUNT(*) AS orders,
			SUM(` + settlementRevenue + `) AS revenue, SUM(o.cost_total) AS outbound_cost,
			SUM(o.ship_cost_total) AS shipping_cost, SUM(o.fee_total) AS fees, SUM(o.profit_amount) AS profit`
		if err := f.Apply(settledOrders(tx, projectID, status, from, to)).Select(fields, grain).
			Group("bucket").Order("bucket").Scan(&settlements).Error; err != nil {
			return err
		}
		return tx.Model(&PostAdjustmentEntity{}).
			Where("project_id = ? AND adjust_day >= CAST(? AS date) AND adjust_day < CAST(? AS date)", projectID, from.Format(time.DateOnly), to.Format(time.DateOnly)).
			Where("kind IN ?", []string{"refund", "after_sale_cost"}).
			Select("date_trunc(?, CAST(adjust_day AS timestamp)) AT TIME ZONE 'UTC' AS bucket, SUM(base_amount) AS adjustments", grain).
			Group("bucket").Order("bucket").Scan(&adjustments).Error
	})
	return settlements, adjustments, err
}

func settledOrders(tx *gorm.DB, projectID, status string, from, to time.Time) *gorm.DB {
	return tx.Table(OrderEntity{}.TableName()+" AS o").Where("o.project_id = ? AND o.status = ? AND o.frozen_at IS NOT NULL", projectID, status).
		Where("o.completed_at >= ? AND o.completed_at < ?", from, to)
}

// SettlementDetailRow 是财务列表里一个冻结订单的金额快照。
type SettlementDetailRow struct {
	WorkbenchOrderRow
	CompletedAt  time.Time
	Revenue      int64
	OutboundCost int64
	ShippingCost int64
	Profit       int64
}

// SettlementOrders 分页读取时间窗内的冻结订单。
func (m *OrderModel) SettlementOrders(ctx context.Context, projectID, status string, from, to time.Time, offset, limit int) ([]SettlementDetailRow, int64, error) {
	var rows []SettlementDetailRow
	var total int64
	err := rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
		q := settledOrders(tx, projectID, status, from, to)
		if err := q.Count(&total).Error; err != nil {
			return err
		}
		return q.Select(workbenchOrderColumns + ", o.completed_at, " + settlementRevenue + " AS revenue, o.cost_total AS outbound_cost, o.ship_cost_total AS shipping_cost, o.profit_amount AS profit").
			Order("o.completed_at DESC, o.id DESC").Offset(offset).Limit(limit).Scan(&rows).Error
	})
	return rows, total, err
}
