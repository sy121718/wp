package model

import (
	"context"
	"time"

	"gorm.io/gorm"
)

type OrderCarrierEntity struct {
	ID        string `gorm:"column:id;primaryKey"`
	ProjectID string `gorm:"column:project_id;not null"`
	Code      string `gorm:"column:code;not null"`
	Name      string `gorm:"column:name;not null"`

	TrackingURLTemplate string `gorm:"column:tracking_url_template;not null"`
	Status              string `gorm:"column:status;not null"`
	Sort                int    `gorm:"column:sort;not null"`

	Metadata   []byte    `gorm:"column:metadata;not null"`
	CreateTime time.Time `gorm:"column:create_time;not null"`
	UpdateTime time.Time `gorm:"column:update_time;not null"`
}

func (OrderCarrierEntity) TableName() string { return "order_carriers" }

type OrderCarrierModel struct{ db *gorm.DB }

func NewOrderCarrierModel(db *gorm.DB) *OrderCarrierModel { return &OrderCarrierModel{db: db} }

func (m *OrderCarrierModel) List(ctx context.Context, projectID string, includeDisabled bool) (list []*OrderCarrierEntity, err error) {
	q := m.db.WithContext(ctx).Model(&OrderCarrierEntity{}).Where("project_id = ?", projectID)
	if !includeDisabled {
		q = q.Where("status = ?", "active")
	}
	err = q.Order("sort ASC, code ASC").Find(&list).Error
	return list, err
}

func (m *OrderCarrierModel) Get(ctx context.Context, id, projectID string) (e *OrderCarrierEntity, err error) {
	e = &OrderCarrierEntity{}
	err = m.db.WithContext(ctx).Model(&OrderCarrierEntity{}).
		Where("id = ? AND project_id = ?", id, projectID).First(e).Error
	return e, err
}

func (m *OrderCarrierModel) CodeExists(ctx context.Context, projectID, code, excludeID string) (exists bool, err error) {
	q := m.db.WithContext(ctx).Model(&OrderCarrierEntity{}).
		Where("project_id = ? AND upper(code) = upper(?)", projectID, code)
	if excludeID != "" {
		q = q.Where("id <> ?", excludeID)
	}
	var n int64
	if err = q.Count(&n).Error; err != nil {
		return false, err
	}
	return n > 0, nil
}

func (m *OrderCarrierModel) Create(ctx context.Context, e *OrderCarrierEntity) error {
	return m.db.WithContext(ctx).Create(e).Error
}

func (m *OrderCarrierModel) Update(ctx context.Context, e *OrderCarrierEntity) error {
	return m.db.WithContext(ctx).Model(&OrderCarrierEntity{}).Where("id = ?", e.ID).Save(e).Error
}

// CountShipmentsByCarrier 数历史发货单对该承运商的引用：有引用就不许删（外键悬空）。
func (m *OrderCarrierModel) CountShipmentsByCarrier(ctx context.Context, projectID, carrierID string) (int64, error) {
	var n int64
	err := m.db.WithContext(ctx).Model(&OrderShipmentEntity{}).
		Where("project_id = ? AND carrier_id = ?", projectID, carrierID).
		Count(&n).Error
	return n, err
}

func (m *OrderCarrierModel) Delete(ctx context.Context, id, projectID string) error {
	return m.db.WithContext(ctx).Where("id = ? AND project_id = ?", id, projectID).
		Delete(&OrderCarrierEntity{}).Error
}
