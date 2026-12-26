package model

import (
	"context"
	"time"

	"gorm.io/gorm"

	"go_wp/pkg/pagination"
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

// 与 orderBaseRevenue 一致：冻结主币总额已含初始运费，只有更正差额单独换汇。
const settlementRate = "(CASE WHEN o.fx_rate > 0 THEN o.fx_rate ELSE 1 END)"
const baseRevenueSQL = `(CASE WHEN o.base_total = 0 AND o.total <> 0 AND NOT (o.subtotal > 0 AND o.discount_amount=o.subtotal AND o.shipping_total=0)
	THEN ROUND(o.total::numeric * ` + settlementRate + `) ELSE o.base_total END
	+ ROUND((o.customer_shipping_fee::numeric - o.shipping_total) * ` + settlementRate + `))`
const settlementRevenue = "(" + baseRevenueSQL + " - o.refund_total)"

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
		// 调整按自己的记账日入桶，不能再按原单完结日截断。按订单维度下钻时
		// 复用相同的支付与来源条件。费用为正，售后冲正的负数也保持原符号。
		q := tx.Table(PostAdjustmentEntity{}.TableName()+" AS a").
			Joins("JOIN orders AS o ON o.id = a.order_id AND o.project_id = a.project_id").
			Where("a.project_id = ? AND a.adjust_day >= CAST(? AS date) AND a.adjust_day < CAST(? AS date)", projectID, from.Format(time.DateOnly), to.Format(time.DateOnly))
		return f.Apply(q).
			Select("date_trunc(?, CAST(a.adjust_day AS timestamp)) AT TIME ZONE 'UTC' AS bucket, SUM(a.base_amount) AS adjustments", grain).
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
func (m *OrderModel) SettlementOrders(ctx context.Context, projectID, status string, from, to time.Time, resolve pagination.Range) ([]SettlementDetailRow, int64, error) {
	var rows []SettlementDetailRow
	var total int64
	err := rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
		q := settledOrders(tx, projectID, status, from, to)
		if err := q.Count(&total).Error; err != nil {
			return err
		}
		offset, limit := resolve(total)
		if total == 0 || limit <= 0 {
			return nil
		}
		return q.Select(workbenchOrderColumns + ", o.completed_at, " + settlementRevenue + " AS revenue, o.cost_total AS outbound_cost, o.ship_cost_total AS shipping_cost, o.profit_amount AS profit").
			Order("o.completed_at DESC, o.id DESC").Offset(offset).Limit(limit).Scan(&rows).Error
	})
	return rows, total, err
}
