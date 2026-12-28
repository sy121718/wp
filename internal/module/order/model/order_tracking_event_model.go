package model

import (
	"context"
	"time"

	"go_wp/pkg/rls"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// TrackingEventEntity 保留当次发运身份与运单快照，重复使用单号时历史仍归原包。
type TrackingEventEntity struct {
	ProjectID   string    `gorm:"column:project_id"`
	OrderID     uint64    `gorm:"column:order_id"`
	SourceKind  string    `gorm:"column:source_kind"`
	SourceID    string    `gorm:"column:source_id"`
	TrackingNo  string    `gorm:"column:tracking_no"`
	CarrierName string    `gorm:"column:carrier_name"`
	OccurredAt  time.Time `gorm:"column:occurred_at"`
	Status      string    `gorm:"column:status"`
	Location    string    `gorm:"column:location"`
	Detail      string    `gorm:"column:detail"`
	OperatorID  uint64    `gorm:"column:operator_id"`
}

func (TrackingEventEntity) TableName() string { return "order_tracking_events" }

// TrackingOrdersTx 与发货、分包和冲销共用订单锁；按主键顺序避免交叉批次死锁。
func (m *OrderModel) TrackingOrdersTx(ctx context.Context, tx *gorm.DB, project string, nos []string, lock bool) ([]OrderEntity, error) {
	var rows []OrderEntity
	q := tx.WithContext(ctx).Model(&OrderEntity{}).Select("id, order_no, source_site_id").Where("project_id = ? AND order_no IN ?", project, nos).Order("id")
	if lock {
		q = q.Clauses(clause.Locking{Strength: "UPDATE"})
	}
	err := q.Find(&rows).Error
	return rows, err
}

func (m *OrderModel) TrackingPackagesTx(ctx context.Context, tx *gorm.DB, project string, ids []uint64, nos []string) ([]PackagePlanEntity, error) {
	var rows []PackagePlanEntity
	err := tx.WithContext(ctx).Model(&PackagePlanEntity{}).Select("id, order_id, carrier_name, tracking_no, status").Where("project_id = ? AND order_id IN ? AND tracking_no IN ?", project, ids, nos).Find(&rows).Error
	return rows, err
}

func (m *OrderShipmentModel) TrackingShipmentsTx(ctx context.Context, tx *gorm.DB, project string, ids []uint64, nos []string) ([]OrderShipmentEntity, error) {
	var rows []OrderShipmentEntity
	err := tx.WithContext(ctx).Model(&OrderShipmentEntity{}).Select("id, order_id, carrier_name, tracking_no").Where("project_id = ? AND order_id IN ? AND tracking_no IN ?", project, ids, nos).Find(&rows).Error
	return rows, err
}

func (m *OrderModel) TrackingEventsTx(ctx context.Context, tx *gorm.DB, project string, ids []uint64, times []time.Time) ([]TrackingEventEntity, error) {
	var rows []TrackingEventEntity
	err := tx.WithContext(ctx).Model(&TrackingEventEntity{}).Where("project_id = ? AND order_id IN ? AND occurred_at IN ?", project, ids, times).Find(&rows).Error
	return rows, err
}

func (m *OrderModel) CreateTrackingBatchTx(ctx context.Context, tx *gorm.DB, events []TrackingEventEntity) error {
	return tx.WithContext(ctx).Model(&TrackingEventEntity{}).Create(&events).Error
}

func (m *OrderModel) TrackingHistory(ctx context.Context, project string, id uint64) ([]TrackingEventEntity, error) {
	return rls.InProjectScopeTx(ctx, m.db, project, func(tx *gorm.DB) ([]TrackingEventEntity, error) {
		var rows []TrackingEventEntity
		err := tx.WithContext(ctx).Where("project_id = ? AND order_id = ?", project, id).Order("occurred_at DESC, tracking_no, source_id").Find(&rows).Error
		return rows, err
	})
}
