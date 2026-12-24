package model

import (
	"context"
	"time"

	"gorm.io/gorm"

	"go_wp/pkg/rls"
)

type OrderShipmentEntity struct {
	ID           string    `gorm:"column:id;primaryKey"`
	ProjectID    string    `gorm:"column:project_id;not null"`
	OrderID      uint64    `gorm:"column:order_id;not null"`
	ShipmentNo   string    `gorm:"column:shipment_no;not null"`
	CarrierID    *string   `gorm:"column:carrier_id"`
	CarrierName  string    `gorm:"column:carrier_name;not null"`
	TrackingNo   string    `gorm:"column:tracking_no;not null"`
	ShippedAt    time.Time `gorm:"column:shipped_at;not null"`
	OperatorID   int64     `gorm:"column:operator_id;not null"`
	OperatorName string    `gorm:"column:operator_name;not null"`
	Remark       string    `gorm:"column:remark;not null"`

	RequestID  string    `gorm:"column:request_id;not null"`
	CreateTime time.Time `gorm:"column:create_time;not null"`
}

func (OrderShipmentEntity) TableName() string { return "order_shipments" }

type OrderShipmentItemEntity struct {
	ID          int64   `gorm:"column:id;primaryKey"`
	ShipmentID  string  `gorm:"column:shipment_id;not null"`
	OrderItemID uint64  `gorm:"column:order_item_id;not null"`
	WarehouseID string  `gorm:"column:warehouse_id;not null"`
	StockID     *string `gorm:"column:stock_id"`
	Quantity    int     `gorm:"column:quantity;not null"`
}

func (OrderShipmentItemEntity) TableName() string { return "order_shipment_items" }

type OrderShipmentModel struct{ db *gorm.DB }

func NewOrderShipmentModel(db *gorm.DB) *OrderShipmentModel { return &OrderShipmentModel{db: db} }

func (m *OrderShipmentModel) CreateTx(ctx context.Context, tx *gorm.DB, e *OrderShipmentEntity,
	items []*OrderShipmentItemEntity) (err error) {
	if err = tx.WithContext(ctx).Create(e).Error; err != nil {
		return err
	}
	for _, it := range items {
		it.ShipmentID = e.ID
	}
	if len(items) == 0 {

		return nil
	}
	return tx.WithContext(ctx).Create(&items).Error
}

func (m *OrderShipmentModel) ListByOrder(ctx context.Context, projectID string, orderID uint64) (list []*OrderShipmentEntity, err error) {
	err = rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
		return tx.Model(&OrderShipmentEntity{}).Where("project_id = ? AND order_id = ?", projectID, orderID).
			Order("shipped_at ASC, create_time ASC, id ASC").Find(&list).Error
	})
	return list, err
}

// ShipmentProgress 将直发与分包分别聚合后关联，避免一行多次发货和多次分包互相放大。
type ShipmentProgress struct {
	OrderID, ItemID         uint64
	Direct, Packed, Planned int
	LatestShipmentNo        string
}

func (m *OrderShipmentModel) Progress(ctx context.Context, project string, ids []uint64) ([]ShipmentProgress, error) {
	return rls.InProjectScopeTx(ctx, m.db, project, func(tx *gorm.DB) ([]ShipmentProgress, error) {
		return m.ProgressTx(ctx, tx, project, ids)
	})
}

func (m *OrderShipmentModel) ProgressTx(ctx context.Context, tx *gorm.DB, project string, ids []uint64) ([]ShipmentProgress, error) {
	if len(ids) == 0 {
		return nil, nil
	}
	if err := rls.ScopeTx(tx, project); err != nil {
		return nil, err
	}
	var rows []ShipmentProgress
	direct := tx.WithContext(ctx).Table("order_shipments AS sh").
		Select("sh.order_id, si.order_item_id, SUM(si.quantity) AS direct").
		Joins("JOIN order_shipment_items si ON si.shipment_id=sh.id").
		Where("sh.project_id=? AND sh.order_id IN ?", project, ids).Group("sh.order_id, si.order_item_id")
	packages := tx.WithContext(ctx).Table("order_package_plans AS p").
		Select("p.order_id, pi.order_item_id, SUM(pi.quantity) AS planned, SUM(pi.quantity) FILTER (WHERE p.status='packed') AS packed").
		Joins("JOIN order_package_plan_items pi ON pi.package_plan_id=p.id AND pi.project_id=p.project_id").
		Where("p.project_id=? AND p.order_id IN ? AND p.status <> 'cancelled'", project, ids).Group("p.order_id, pi.order_item_id")
	latest := tx.WithContext(ctx).Table("order_shipments").
		Select("DISTINCT ON (order_id) order_id, shipment_no").Where("project_id=? AND order_id IN ?", project, ids).
		Order("order_id, shipped_at DESC, create_time DESC, id DESC")
	err := tx.WithContext(ctx).Table("order_items AS i").
		Select("i.order_id, i.id AS item_id, d.direct, p.packed, p.planned, l.shipment_no AS latest_shipment_no").
		Joins("JOIN orders o ON o.id=i.order_id").
		Joins("LEFT JOIN (?) d ON d.order_id=i.order_id AND d.order_item_id=i.id", direct).
		Joins("LEFT JOIN (?) p ON p.order_id=i.order_id AND p.order_item_id=i.id", packages).
		Joins("LEFT JOIN (?) l ON l.order_id=i.order_id", latest).
		Where("o.project_id=? AND i.order_id IN ?", project, ids).Scan(&rows).Error
	return rows, err
}

func (m *OrderShipmentModel) FindByRequestID(ctx context.Context, projectID, requestID string) (e *OrderShipmentEntity, err error) {
	if requestID == "" {
		return nil, nil
	}
	e = &OrderShipmentEntity{}
	err = rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
		return tx.WithContext(ctx).Model(&OrderShipmentEntity{}).
			Where("project_id = ? AND request_id = ?", projectID, requestID).First(e).Error
	})
	if err != nil {
		if err == gorm.ErrRecordNotFound {
			return nil, nil
		}
		return nil, err
	}
	return e, nil
}

func (m *OrderShipmentModel) CountShipmentsOnDayTx(ctx context.Context, tx *gorm.DB,
	projectID string, dayStart, dayEnd time.Time) (n int64, err error) {
	err = tx.WithContext(ctx).Model(&OrderShipmentEntity{}).
		Where("project_id = ? AND create_time >= ? AND create_time < ?", projectID, dayStart, dayEnd).
		Count(&n).Error
	return n, err
}

// NextShipmentSeqTx 在事务级顾问锁下为当天发货单分配严格递增序号，避免并发 COUNT(*)+1 撞号。
func (m *OrderShipmentModel) NextShipmentSeqTx(ctx context.Context, tx *gorm.DB,
	projectID, prefix string, dayStart, dayEnd time.Time) (int64, error) {
	if err := tx.WithContext(ctx).Exec("SELECT pg_advisory_xact_lock(hashtextextended(?, 0))",
		"order_shipment_no:"+projectID+":"+prefix).Error; err != nil {
		return 0, err
	}
	var count int64
	if err := tx.WithContext(ctx).Model(&OrderShipmentEntity{}).
		Where("project_id = ? AND create_time >= ? AND create_time < ?", projectID, dayStart, dayEnd).
		Count(&count).Error; err != nil {
		return 0, err
	}
	var maxSeq int64
	if err := tx.WithContext(ctx).Raw(`
		SELECT COALESCE(MAX(CAST(SUBSTRING(shipment_no FROM CAST(? AS integer)) AS BIGINT)), 0)
		FROM order_shipments
		WHERE project_id = ? AND shipment_no LIKE ? AND SUBSTRING(shipment_no FROM CAST(? AS integer)) ~ '^[0-9]+$'
	`, len(prefix)+1, projectID, prefix+"%", len(prefix)+1).Scan(&maxSeq).Error; err != nil {
		return 0, err
	}
	if maxSeq > count {
		return maxSeq + 1, nil
	}
	return count + 1, nil
}

func (m *OrderShipmentModel) WarehouseByOrderItem(ctx context.Context, orderItemIDs []uint64) (out map[uint64]string, err error) {
	out = make(map[uint64]string, len(orderItemIDs))
	if len(orderItemIDs) == 0 {
		return out, nil
	}
	var rows []struct {
		OrderItemID uint64 `gorm:"column:order_item_id"`
		WarehouseID string `gorm:"column:warehouse_id"`
	}

	if err = m.db.WithContext(ctx).Model(&OrderShipmentItemEntity{}).
		Select("order_item_id, warehouse_id").
		Where("order_item_id IN ?", orderItemIDs).
		Order("id DESC").Scan(&rows).Error; err != nil {
		return nil, err
	}
	for _, r := range rows {
		if _, seen := out[r.OrderItemID]; !seen {
			out[r.OrderItemID] = r.WarehouseID
		}
	}
	return out, nil
}
