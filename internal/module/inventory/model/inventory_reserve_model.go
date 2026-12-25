package inventorymodel

import (
	"context"
	"time"

	"go_wp/pkg/rls"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

func (m *Model) UpdateStockReservedTx(ctx context.Context, tx *gorm.DB, projectID, id string, delta int, at time.Time) (affected int64, err error) {
	res := tx.WithContext(ctx).Model(&StockEntity{}).
		Where("id = ? AND project_id = ?", id, projectID).
		Where("reserved_quantity + ? >= 0", delta).
		Where("reserved_quantity + ? <= quantity", delta).
		Updates(map[string]any{
			"reserved_quantity": gorm.Expr("reserved_quantity + ?", delta),
			"update_time":       at,
		})
	return res.RowsAffected, res.Error
}

// Reservation 是一个来源在一条库存行上的未核销数量。
type Reservation struct {
	ProjectID, StockID, SourceType, SourceRef string
	Quantity                                  int
	UpdateTime                                time.Time
}

func (Reservation) TableName() string { return "inventory_reservations" }

type ReservationRow struct {
	Reservation
	WarehouseID, WarehouseCode, SKUCode string
	VariantID                           *string
	OnHand, Reserved                    int
}

func (m *Model) AddReservationTx(ctx context.Context, tx *gorm.DB, r Reservation) error {
	return tx.WithContext(ctx).Clauses(clause.OnConflict{
		Columns:   []clause.Column{{Name: "project_id"}, {Name: "source_type"}, {Name: "source_ref"}, {Name: "stock_id"}},
		DoUpdates: clause.Assignments(map[string]any{"quantity": gorm.Expr("inventory_reservations.quantity + EXCLUDED.quantity"), "update_time": r.UpdateTime}),
	}).Create(&r).Error
}

// LockReservationsTx 同时锁定来源明细和实际库存行，不根据仓库当前可售状态重选预占仓。
func (m *Model) LockReservationsTx(ctx context.Context, tx *gorm.DB, project, source, ref string) ([]ReservationRow, error) {
	if err := rls.ScopeTx(tx, project); err != nil {
		return nil, err
	}
	var rows []ReservationRow
	err := tx.WithContext(ctx).Table("inventory_stocks AS s").
		Select("r.*, s.warehouse_id, s.variant_id, s.sku_code, s.quantity AS on_hand, s.reserved_quantity AS reserved, (SELECT code FROM inventory_warehouses WHERE id=s.warehouse_id) AS warehouse_code").
		Joins("JOIN inventory_reservations AS r ON r.stock_id=s.id AND r.project_id=s.project_id").
		Where("r.project_id = ? AND r.source_type = ? AND r.source_ref = ?", project, source, ref).
		// 全仓统一按 (warehouse_id, sku_code, id) 升序加锁，与 ReserveStock / ChangeStock 锁序一致，避免并发死锁 (40P01)。
		Order("s.warehouse_id ASC, s.sku_code ASC, s.id ASC").Clauses(clause.Locking{Strength: "UPDATE"}).Find(&rows).Error
	return rows, err
}

// ConsumeReservationTx 来源明细只保留正余额，归零与预占汇总扣减同事务提交。
func (m *Model) ConsumeReservationTx(ctx context.Context, tx *gorm.DB, r Reservation, n int, at time.Time) (int64, error) {
	if n <= 0 || n > r.Quantity {
		return 0, nil
	}
	q := tx.WithContext(ctx).Model(&Reservation{}).
		Where("project_id = ? AND source_type = ? AND source_ref = ? AND stock_id = ? AND quantity = ?", r.ProjectID, r.SourceType, r.SourceRef, r.StockID, r.Quantity)
	var result *gorm.DB
	if n == r.Quantity {
		result = q.Delete(&Reservation{})
	} else {
		result = q.Updates(map[string]any{"quantity": r.Quantity - n, "update_time": at})
	}
	if result.Error != nil || result.RowsAffected != 1 {
		return result.RowsAffected, result.Error
	}
	return m.UpdateStockReservedTx(ctx, tx, r.ProjectID, r.StockID, -n, at)
}
