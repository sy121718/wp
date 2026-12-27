package model

import (
	"context"
	"strings"

	"gorm.io/gorm"

	"go_wp/pkg/rls"
)

// TrackingNosByOrderIDs 一次性批量读取当前页订单在分包方案与发货单中的全部非空运单号（去重保序）。
func (m *OrderModel) TrackingNosByOrderIDs(ctx context.Context, projectID string, orderIDs []uint64) (map[uint64][]string, error) {
	clean := normalizeUintIDs(orderIDs)
	out := make(map[uint64][]string, len(clean))
	if len(clean) == 0 || strings.TrimSpace(projectID) == "" {
		return out, nil
	}
	err := rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
		seen := make(map[uint64]map[string]struct{}, len(clean))
		appendUnique := func(orderID uint64, raw string) {
			no := strings.TrimSpace(raw)
			if no == "" {
				return
			}
			mset := seen[orderID]
			if mset == nil {
				mset = make(map[string]struct{}, 4)
				seen[orderID] = mset
			}
			if _, ok := mset[no]; ok {
				return
			}
			mset[no] = struct{}{}
			out[orderID] = append(out[orderID], no)
		}

		var pkgRows []struct {
			OrderID    uint64 `gorm:"column:order_id"`
			TrackingNo string `gorm:"column:tracking_no"`
		}
		if err := tx.WithContext(ctx).Table("order_package_plans").
			Select("order_id, tracking_no").
			Where("project_id = ? AND order_id IN ? AND status <> 'cancelled' AND TRIM(tracking_no) <> ''", projectID, clean).
			Order("order_id ASC, package_no ASC, sort ASC, id ASC").
			Scan(&pkgRows).Error; err != nil {
			return err
		}
		for _, r := range pkgRows {
			appendUnique(r.OrderID, r.TrackingNo)
		}

		var shipRows []struct {
			OrderID    uint64 `gorm:"column:order_id"`
			TrackingNo string `gorm:"column:tracking_no"`
		}
		if err := tx.WithContext(ctx).Table("order_shipments").
			Select("order_id, tracking_no").
			Where("project_id = ? AND order_id IN ? AND TRIM(tracking_no) <> ''", projectID, clean).
			Order("order_id ASC, shipped_at ASC, create_time ASC, id ASC").
			Scan(&shipRows).Error; err != nil {
			return err
		}
		for _, r := range shipRows {
			appendUnique(r.OrderID, r.TrackingNo)
		}
		return nil
	})
	return out, err
}
