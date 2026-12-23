package model

import (
	"context"
	"strings"
	"time"

	"gorm.io/gorm"

	"go_wp/pkg/rls"
)

// PackagePlanEntity 是 order_package_plans 的一行（运营分包方案）。
type PackagePlanEntity struct {
	ID                string    `gorm:"column:id;primaryKey"`
	ProjectID         string    `gorm:"column:project_id;not null"`
	OrderID           uint64    `gorm:"column:order_id;not null"`
	PackageNo         int       `gorm:"column:package_no;not null"`
	Sort              int       `gorm:"column:sort;not null"`
	Status            string    `gorm:"column:status;not null"`
	OutboundSourceRef string    `gorm:"column:outbound_source_ref;not null"`
	CarrierName       string    `gorm:"column:carrier_name;not null"`
	TrackingNo        string    `gorm:"column:tracking_no;not null"`
	Remark            string    `gorm:"column:remark;not null"`
	CreateTime        time.Time `gorm:"column:create_time;not null"`
	UpdateTime        time.Time `gorm:"column:update_time;not null"`
}

func (PackagePlanEntity) TableName() string { return "order_package_plans" }

// PackagePlanItemEntity 是 order_package_plan_items 的一行。
type PackagePlanItemEntity struct {
	ID            string    `gorm:"column:id;primaryKey"`
	ProjectID     string    `gorm:"column:project_id;not null"`
	PackagePlanID string    `gorm:"column:package_plan_id;not null"`
	OrderItemID   uint64    `gorm:"column:order_item_id;not null"`
	Quantity      int       `gorm:"column:quantity;not null"`
	CreateTime    time.Time `gorm:"column:create_time;not null"`
}

func (PackagePlanItemEntity) TableName() string { return "order_package_plan_items" }

// CreatePackagePlansTx 建分包方案与明细（同事务）。
func (m *OrderModel) CreatePackagePlansTx(ctx context.Context, tx *gorm.DB, plans []*PackagePlanEntity,
	items []*PackagePlanItemEntity) error {
	if len(plans) == 0 {
		return nil
	}
	if err := rls.ScopeTx(tx, plans[0].ProjectID); err != nil {
		return err
	}
	if err := tx.WithContext(ctx).Create(&plans).Error; err != nil {
		return err
	}
	if len(items) == 0 {
		return nil
	}
	return tx.WithContext(ctx).Create(&items).Error
}

// ListPackagePlansTx 列订单分包方案。
func (m *OrderModel) ListPackagePlansTx(ctx context.Context, tx *gorm.DB, projectID string, orderID uint64) (
	[]*PackagePlanEntity, error) {
	if err := rls.ScopeTx(tx, projectID); err != nil {
		return nil, err
	}
	out := make([]*PackagePlanEntity, 0, 4)
	err := tx.WithContext(ctx).Model(&PackagePlanEntity{}).
		Where("project_id = ? AND order_id = ?", projectID, orderID).
		Order("package_no ASC, id ASC").Find(&out).Error
	return out, err
}

// ListPackagePlanItemsTx 列某分包明细。
func (m *OrderModel) ListPackagePlanItemsTx(ctx context.Context, tx *gorm.DB, projectID, planID string) (
	[]*PackagePlanItemEntity, error) {
	if err := rls.ScopeTx(tx, projectID); err != nil {
		return nil, err
	}
	out := make([]*PackagePlanItemEntity, 0, 4)
	err := tx.WithContext(ctx).Model(&PackagePlanItemEntity{}).
		Where("project_id = ? AND package_plan_id = ?", projectID, planID).Find(&out).Error
	return out, err
}

// UpdatePackagePlanShipmentTx 回填分包运单号 / 承运商并置状态（发包回执用）。
func (m *OrderModel) UpdatePackagePlanShipmentTx(ctx context.Context, tx *gorm.DB,
	projectID, planID, status, carrierName, trackingNo string) error {
	if err := rls.ScopeTx(tx, projectID); err != nil {
		return err
	}
	fields := map[string]any{"status": status, "update_time": time.Now().UTC()}
	if strings.TrimSpace(carrierName) != "" {
		fields["carrier_name"] = strings.TrimSpace(carrierName)
	}
	if strings.TrimSpace(trackingNo) != "" {
		fields["tracking_no"] = strings.TrimSpace(trackingNo)
	}
	return tx.WithContext(ctx).Model(&PackagePlanEntity{}).Where("id = ?", planID).Updates(fields).Error
}

// UpdatePackagePlanStatusTx 更新分包状态。
func (m *OrderModel) UpdatePackagePlanStatusTx(ctx context.Context, tx *gorm.DB, projectID, planID, status string) error {
	if err := rls.ScopeTx(tx, projectID); err != nil {
		return err
	}
	return tx.WithContext(ctx).Model(&PackagePlanEntity{}).Where("id = ?", planID).
		Updates(map[string]any{"status": status, "update_time": time.Now().UTC()}).Error
}

// PackageQuantitiesTx 汇总指定订单已经分包的件数（单次 IN 查询，避免事务内 N+1）。
func (m *OrderModel) PackageQuantitiesTx(ctx context.Context, tx *gorm.DB, projectID string, plans []*PackagePlanEntity) (map[uint64]int, error) {
	out := make(map[uint64]int)
	if len(plans) == 0 {
		return out, nil
	}
	if err := rls.ScopeTx(tx, projectID); err != nil {
		return nil, err
	}
	planIDs := make([]string, 0, len(plans))
	for _, plan := range plans {
		if plan != nil && plan.ID != "" {
			planIDs = append(planIDs, plan.ID)
		}
	}
	if len(planIDs) == 0 {
		return out, nil
	}
	var rows []struct {
		OrderItemID uint64 `gorm:"column:order_item_id"`
		Qty         int    `gorm:"column:qty"`
	}
	if err := tx.WithContext(ctx).Model(&PackagePlanItemEntity{}).
		Select("order_item_id, COALESCE(SUM(quantity), 0) AS qty").
		Where("project_id = ? AND package_plan_id IN ?", projectID, planIDs).
		Group("order_item_id").Scan(&rows).Error; err != nil {
		return nil, err
	}
	for _, r := range rows {
		out[r.OrderItemID] = r.Qty
	}
	return out, nil
}
