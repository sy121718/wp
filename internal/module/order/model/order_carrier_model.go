package model

import (
	"context"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"go_wp/pkg/rls"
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
	err = rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
		q := tx.WithContext(ctx).Model(&OrderCarrierEntity{}).Where("project_id = ?", projectID)
		if !includeDisabled {
			q = q.Where("status = ?", "active")
		}
		return q.Order("sort ASC, code ASC").Find(&list).Error
	})
	return list, err
}

func (m *OrderCarrierModel) Get(ctx context.Context, id, projectID string) (e *OrderCarrierEntity, err error) {
	e = &OrderCarrierEntity{}
	err = rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
		return tx.WithContext(ctx).Model(&OrderCarrierEntity{}).
			Where("id = ? AND project_id = ?", id, projectID).First(e).Error
	})
	return e, err
}

func (m *OrderCarrierModel) CodeExists(ctx context.Context, projectID, code, excludeID string) (exists bool, err error) {
	var n int64
	err = rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
		q := tx.WithContext(ctx).Model(&OrderCarrierEntity{}).
			Where("project_id = ? AND upper(code) = upper(?)", projectID, code)
		if excludeID != "" {
			q = q.Where("id <> ?", excludeID)
		}
		return q.Count(&n).Error
	})
	if err != nil {
		return false, err
	}
	return n > 0, nil
}

func (m *OrderCarrierModel) Create(ctx context.Context, e *OrderCarrierEntity) error {
	return rls.InProjectScope(ctx, m.db, e.ProjectID, func(tx *gorm.DB) error {
		return tx.WithContext(ctx).Create(e).Error
	})
}

func (m *OrderCarrierModel) Update(ctx context.Context, e *OrderCarrierEntity) error {
	return rls.InProjectScope(ctx, m.db, e.ProjectID, func(tx *gorm.DB) error {
		return tx.WithContext(ctx).Model(&OrderCarrierEntity{}).
			Where("id = ? AND project_id = ?", e.ID, e.ProjectID).Save(e).Error
	})
}

// CountShipmentsByCarrier 数历史发货单对该承运商的引用：有引用就不许删（外键悬空）。
func (m *OrderCarrierModel) CountShipmentsByCarrier(ctx context.Context, projectID, carrierID string) (int64, error) {
	var n int64
	err := rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
		return tx.WithContext(ctx).Model(&OrderShipmentEntity{}).
			Where("project_id = ? AND carrier_id = ?", projectID, carrierID).
			Count(&n).Error
	})
	return n, err
}

func (m *OrderCarrierModel) Delete(ctx context.Context, id, projectID string) error {
	return rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
		return tx.WithContext(ctx).Where("id = ? AND project_id = ?", id, projectID).
			Delete(&OrderCarrierEntity{}).Error
	})
}

func (m *OrderCarrierModel) InTx(ctx context.Context, projectID string, fn func(tx *gorm.DB) error) error {
	return rls.InProjectScope(ctx, m.db, projectID, fn)
}

func (m *OrderCarrierModel) ListByIDsTx(ctx context.Context, tx *gorm.DB, projectID string, ids []string) ([]*OrderCarrierEntity, error) {
	if len(ids) == 0 {
		return nil, nil
	}
	var list []*OrderCarrierEntity
	if err := tx.WithContext(ctx).Model(&OrderCarrierEntity{}).
		Where("project_id = ? AND id IN ?", projectID, ids).Order("id").Clauses(clause.Locking{Strength: "UPDATE"}).Find(&list).Error; err != nil {
		return nil, err
	}
	return list, nil
}

func (m *OrderCarrierModel) UpdateStatusBatchTx(ctx context.Context, tx *gorm.DB, projectID string, ids []string, status string, updatedAt time.Time) (int64, error) {
	if len(ids) == 0 {
		return 0, nil
	}
	res := tx.WithContext(ctx).Model(&OrderCarrierEntity{}).
		Where("project_id = ? AND id IN ?", projectID, ids).
		Updates(map[string]any{"status": status, "update_time": updatedAt})
	return res.RowsAffected, res.Error
}

func (m *OrderCarrierModel) CountShipmentsByCarriersTx(ctx context.Context, tx *gorm.DB, projectID string, ids []string) (map[string]int64, error) {
	counts := make(map[string]int64, len(ids))
	if len(ids) == 0 {
		return counts, nil
	}
	type row struct {
		CarrierID string `gorm:"column:carrier_id"`
		N         int64  `gorm:"column:n"`
	}
	var rows []row
	if err := tx.WithContext(ctx).Model(&OrderShipmentEntity{}).
		Select("carrier_id, COUNT(*) AS n").
		Where("project_id = ? AND carrier_id IN ?", projectID, ids).
		Group("carrier_id").Find(&rows).Error; err != nil {
		return nil, err
	}
	for _, r := range rows {
		counts[r.CarrierID] = r.N
	}
	return counts, nil
}

func (m *OrderCarrierModel) DeleteBatchTx(ctx context.Context, tx *gorm.DB, projectID string, ids []string) (int64, error) {
	if len(ids) == 0 {
		return 0, nil
	}
	res := tx.WithContext(ctx).Where("project_id = ? AND id IN ?", projectID, ids).
		Delete(&OrderCarrierEntity{})
	return res.RowsAffected, res.Error
}
