package model

import (
	"context"
	"errors"
	"strings"
	"time"

	"gorm.io/gorm"

	"go_wp/pkg/i18n"
	"go_wp/pkg/rls"
)

type OrderRangeSummaryRow struct {
	InvalidFX      bool
	OrderCount     int64 `gorm:"column:order_count"`
	PaidOrderCount int64 `gorm:"column:paid_order_count"`

	NetSales int64 `gorm:"column:net_sales"`
}

var ErrRangeRequired = errors.New("order: 需要显式的区间参数")

func (m *OrderModel) SummaryByRange(ctx context.Context, projectID string, from, to time.Time) (row OrderRangeSummaryRow, err error) {
	if strings.TrimSpace(projectID) == "" {
		return row, ErrProjectRequired
	}
	if from.IsZero() || to.IsZero() {
		return row, ErrRangeRequired
	}
	err = rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
		return tx.Table(OrderEntity{}.TableName()+" AS o").
			Select(orderBucketSelect,
				strings.Join(DefaultSalesStatuses, ","),
				strings.ToUpper(strings.TrimSpace(i18n.GetDefaultCurrency())), strings.Join(DefaultSalesStatuses, ","),
				strings.Join(DefaultSalesStatuses, ",")).
			Where("o.project_id = ?", projectID).
			Where("o.create_time >= ?", from).
			Where("o.create_time < ?", to).
			Scan(&row).Error
	})
	if err == nil && row.InvalidFX {
		return OrderRangeSummaryRow{}, errMissingSnapshot
	}
	return row, err
}
