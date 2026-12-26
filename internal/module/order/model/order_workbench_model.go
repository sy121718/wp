package model

import (
	"context"
	"go_wp/pkg/pagination"
	"strings"
	"time"

	"gorm.io/gorm"

	"go_wp/pkg/rls"
)

// WorkbenchOrderRow 是工作台的订单查询投影。
type WorkbenchOrderRow struct {
	ID              uint64
	OrderNo         string
	Status          string
	Frozen          bool
	CustomerName    string
	CustomerEmail   string
	ReceiverName    string
	Total           int64
	Currency        string
	CreateTime      time.Time
	ShippedAt       *time.Time
	AftersaleActive bool
}

const workbenchOrderColumns = `o.id, o.order_no, o.status, o.customer_name, o.ship_name AS receiver_name, o.total,
	o.currency, o.create_time, o.shipped_at, (o.frozen_at IS NOT NULL) AS frozen`

// LookupWorkbenchOrders 在工程内按订单号及客户、收件信息匹配订单。
func (m *OrderModel) LookupWorkbenchOrders(ctx context.Context, projectID, keyword string, limit int) ([]WorkbenchOrderRow, error) {
	var rows []WorkbenchOrderRow
	like := "%" + strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(keyword) + "%"
	err := rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
		return tx.Table(OrderEntity{}.TableName()+" AS o").Select(workbenchOrderColumns+", o.customer_email").
			Where("o.project_id = ?", projectID).
			Where("(o.order_no ILIKE ? OR o.customer_name ILIKE ? OR o.customer_email ILIKE ? OR o.customer_phone ILIKE ? OR o.ship_name ILIKE ? OR o.ship_phone ILIKE ?)",
				like, like, like, like, like, like).
			Order("o.id DESC").Limit(limit).Scan(&rows).Error
	})
	return rows, err
}

// PendingWorkbenchOrders 按明确的状态条件分页读取未冻结订单。
func (m *OrderModel) PendingWorkbenchOrders(ctx context.Context, projectID string, statuses, activeReturnStatuses []string, resolve pagination.Range) ([]WorkbenchOrderRow, int64, error) {
	var rows []WorkbenchOrderRow
	var total int64
	err := rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
		q := tx.Table(OrderEntity{}.TableName()+" AS o").Where("o.project_id = ?", projectID).
			Where("o.status IN ? AND o.frozen_at IS NULL", statuses)
		if err := q.Count(&total).Error; err != nil {
			return err
		}
		offset, limit := resolve(total)
		return q.Select(workbenchOrderColumns+", EXISTS (?) AS aftersale_active", returnsForOrder(tx, activeReturnStatuses)).
			Order("o.id DESC").Offset(offset).Limit(limit).Scan(&rows).Error
	})
	return rows, total, err
}

// DueFinishOrderIDs 分批查询指定状态、发货时间且没有指定状态售后的订单 ID。
func (m *OrderModel) DueFinishOrderIDs(ctx context.Context, projectID, status string, activeReturnStatuses []string, cutoff time.Time, afterID uint64, limit int) ([]uint64, error) {
	var ids []uint64
	err := rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
		return tx.Table(OrderEntity{}.TableName()+" AS o").Where("o.project_id = ? AND o.id > ?", projectID, afterID).
			Where("o.status = ? AND o.frozen_at IS NULL AND o.shipped_at IS NOT NULL AND o.shipped_at <= ?", status, cutoff).
			Where("NOT EXISTS (?)", returnsForOrder(tx, activeReturnStatuses)).
			Order("o.id").Limit(limit).Pluck("o.id", &ids).Error
	})
	return ids, err
}

// CountWorkbenchOrdersByStatus 统计指定状态的未冻结订单。
func (m *OrderModel) CountWorkbenchOrdersByStatus(ctx context.Context, projectID string, statuses []string) (map[string]int64, error) {
	var groups []struct {
		Status string
		Total  int64
	}
	err := rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
		return tx.Model(&OrderEntity{}).Where("project_id = ? AND frozen_at IS NULL AND status IN ?", projectID, statuses).
			Select("status, COUNT(*) AS total").Group("status").Scan(&groups).Error
	})
	out := make(map[string]int64, len(groups))
	for _, group := range groups {
		out[group.Status] = group.Total
	}
	return out, err
}

// FindWorkbenchOrder 按订单 ID 读取可用于售后表单的列。
func (m *OrderModel) FindWorkbenchOrder(ctx context.Context, projectID string, id uint64) ([]WorkbenchOrderRow, error) {
	var rows []WorkbenchOrderRow
	err := rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
		return tx.Table(OrderEntity{}.TableName()+" AS o").Select(workbenchOrderColumns).
			Where("o.project_id = ? AND o.id = ?", projectID, id).Limit(1).Scan(&rows).Error
	})
	return rows, err
}
