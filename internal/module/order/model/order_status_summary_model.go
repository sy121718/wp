package model

import (
	"context"
	"strings"

	"gorm.io/gorm"

	"go_wp/pkg/rls"
)

// OrderStatusFactsRow 汇总订单在列表与详情状态区展示所需的发货、退货与退款数量事实。
type OrderStatusFactsRow struct {
	ItemQty             int
	ShippedQty          int
	PackageCount        int
	ShippedPackageCount int
	ReturnedQty         int
	ReturnRefundAmount  int64
}

// StatusFactsByOrderIDs 按订单 ID 批量汇总商品件数、发货进度、退货件数及售后退款额。
func (m *OrderModel) StatusFactsByOrderIDs(ctx context.Context, projectID string, orderIDs []uint64) (map[uint64]OrderStatusFactsRow, error) {
	clean := normalizeUintIDs(orderIDs)
	out := make(map[uint64]OrderStatusFactsRow, len(clean))
	if len(clean) == 0 || strings.TrimSpace(projectID) == "" {
		return out, nil
	}
	err := rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
		if err := m.fillItemQtyFactsTx(ctx, tx, clean, out); err != nil {
			return err
		}
		if err := m.fillShipmentFactsTx(ctx, tx, projectID, clean, out); err != nil {
			return err
		}
		if err := m.fillPackageFactsTx(ctx, tx, projectID, clean, out); err != nil {
			return err
		}
		return m.fillReturnFactsTx(ctx, tx, projectID, clean, out)
	})
	return out, err
}

func (m *OrderModel) fillItemQtyFactsTx(ctx context.Context, tx *gorm.DB, orderIDs []uint64, out map[uint64]OrderStatusFactsRow) error {
	var rows []struct {
		OrderID uint64 `gorm:"column:order_id"`
		Qty     int    `gorm:"column:qty"`
	}
	if err := tx.WithContext(ctx).Table("order_items").
		Select("order_id, COALESCE(SUM(quantity), 0) AS qty").
		Where("order_id IN ?", orderIDs).
		Group("order_id").
		Scan(&rows).Error; err != nil {
		return err
	}
	for _, r := range rows {
		cur := out[r.OrderID]
		cur.ItemQty = r.Qty
		out[r.OrderID] = cur
	}
	return nil
}

func (m *OrderModel) fillShipmentFactsTx(ctx context.Context, tx *gorm.DB, projectID string, orderIDs []uint64, out map[uint64]OrderStatusFactsRow) error {
	var rows []struct {
		OrderID uint64 `gorm:"column:order_id"`
		Qty     int    `gorm:"column:qty"`
	}
	if err := tx.WithContext(ctx).Table("order_shipments AS sh").
		Select("sh.order_id, COALESCE(SUM(si.quantity), 0) AS qty").
		Joins("JOIN order_shipment_items AS si ON si.shipment_id = sh.id").
		Where("sh.project_id = ? AND sh.order_id IN ?", projectID, orderIDs).
		Group("sh.order_id").
		Scan(&rows).Error; err != nil {
		return err
	}
	for _, r := range rows {
		cur := out[r.OrderID]
		if r.Qty > cur.ShippedQty {
			cur.ShippedQty = r.Qty
		}
		out[r.OrderID] = cur
	}
	return nil
}

func (m *OrderModel) fillPackageFactsTx(ctx context.Context, tx *gorm.DB, projectID string, orderIDs []uint64, out map[uint64]OrderStatusFactsRow) error {
	var pkgRows []struct {
		OrderID         uint64 `gorm:"column:order_id"`
		PackageCount    int    `gorm:"column:package_count"`
		ShippedPkgCount int    `gorm:"column:shipped_pkg_count"`
	}
	if err := tx.WithContext(ctx).Table("order_package_plans").
		Select("order_id, COUNT(*) AS package_count, COUNT(*) FILTER (WHERE status = 'packed') AS shipped_pkg_count").
		Where("project_id = ? AND order_id IN ?", projectID, orderIDs).
		Group("order_id").
		Scan(&pkgRows).Error; err != nil {
		return err
	}
	for _, r := range pkgRows {
		cur := out[r.OrderID]
		cur.PackageCount = r.PackageCount
		cur.ShippedPackageCount = r.ShippedPkgCount
		out[r.OrderID] = cur
	}

	var qtyRows []struct {
		OrderID   uint64 `gorm:"column:order_id"`
		PackedQty int    `gorm:"column:packed_qty"`
	}
	if err := tx.WithContext(ctx).Table("order_package_plans AS p").
		Select("p.order_id, COALESCE(SUM(pi.quantity), 0) AS packed_qty").
		Joins("JOIN order_package_plan_items AS pi ON pi.package_plan_id = p.id").
		Where("p.project_id = ? AND p.order_id IN ? AND p.status = 'packed'", projectID, orderIDs).
		Group("p.order_id").
		Scan(&qtyRows).Error; err != nil {
		return err
	}
	for _, r := range qtyRows {
		cur := out[r.OrderID]
		if r.PackedQty > cur.ShippedQty {
			cur.ShippedQty = r.PackedQty
		}
		out[r.OrderID] = cur
	}
	return nil
}

func (m *OrderModel) fillReturnFactsTx(ctx context.Context, tx *gorm.DB, projectID string, orderIDs []uint64, out map[uint64]OrderStatusFactsRow) error {
	var retQtyRows []struct {
		OrderID uint64 `gorm:"column:order_id"`
		Qty     int    `gorm:"column:qty"`
	}
	if err := tx.WithContext(ctx).Table("order_returns AS r").
		Select("r.order_id, COALESCE(SUM(ri.quantity), 0) AS qty").
		Joins("JOIN order_return_items AS ri ON ri.return_id = r.id").
		Where("r.project_id = ? AND r.order_id IN ? AND r.status NOT IN ('cancelled', 'rejected') AND r.service_type IN ('return_refund', 'exchange')", projectID, orderIDs).
		Group("r.order_id").
		Scan(&retQtyRows).Error; err != nil {
		return err
	}
	for _, r := range retQtyRows {
		cur := out[r.OrderID]
		cur.ReturnedQty = r.Qty
		out[r.OrderID] = cur
	}

	var refundRows []struct {
		OrderID uint64 `gorm:"column:order_id"`
		Amount  int64  `gorm:"column:amount"`
	}
	if err := tx.WithContext(ctx).Table("order_returns").
		Select("order_id, COALESCE(SUM(refund_amount), 0) AS amount").
		Where("project_id = ? AND order_id IN ? AND status IN ('received', 'completed') AND refund_amount > 0", projectID, orderIDs).
		Group("order_id").
		Scan(&refundRows).Error; err != nil {
		return err
	}
	for _, r := range refundRows {
		cur := out[r.OrderID]
		cur.ReturnRefundAmount = r.Amount
		out[r.OrderID] = cur
	}
	return nil
}
