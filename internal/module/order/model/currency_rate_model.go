package model

import (
	"context"
	"errors"
	"strings"
	"time"

	"gorm.io/gorm"

	"go_wp/pkg/rls"
)

var ErrCurrencyRateNotFound = errors.New("currency rate not found")

func normalizeCurrencyCode(raw string) string { return strings.ToUpper(strings.TrimSpace(raw)) }

type FXOrderRow struct {
	ID         uint64 `gorm:"column:id"`
	Total      int64  `gorm:"column:total"`
	FXRate     string `gorm:"column:fx_rate"`
	FXBaseCode string `gorm:"column:fx_base_code"`
}

func (m *OrderModel) ListFXOrdersByRange(ctx context.Context, projectID string, from, to time.Time,
	f OrderSalesFilter, baseCode string) (rows []FXOrderRow, err error) {
	if strings.TrimSpace(projectID) == "" {
		return nil, ErrProjectRequired
	}
	if from.IsZero() || to.IsZero() {
		return nil, ErrRangeRequired
	}
	base := normalizeCurrencyCode(baseCode)
	if base == "" {
		return nil, ErrRangeRequired
	}
	err = rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
		return salesScope(
			tx.Table(OrderEntity{}.TableName()+" AS o").
				Select("o.id, o.total, CAST(o.fx_rate AS text) AS fx_rate, o.fx_base_code").
				Where("o.fx_rate IS NOT NULL").
				Where("upper(o.fx_base_code) = ?", base),
			projectID, from, to, f,
		).Order("o.id ASC").Scan(&rows).Error
	})
	return rows, err
}

func (m *OrderModel) CountUnconvertedOrders(ctx context.Context, projectID string, from, to time.Time,
	f OrderSalesFilter, baseCode string) (n int64, err error) {
	if strings.TrimSpace(projectID) == "" {
		return 0, ErrProjectRequired
	}
	if from.IsZero() || to.IsZero() {
		return 0, ErrRangeRequired
	}
	base := normalizeCurrencyCode(baseCode)
	if base == "" {
		return 0, ErrRangeRequired
	}
	err = rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
		return salesScope(
			tx.Table(OrderEntity{}.TableName()+" AS o").
				Where("o.fx_rate IS NULL OR upper(o.fx_base_code) <> ?", base),
			projectID, from, to, f,
		).Count(&n).Error
	})
	return n, err
}
