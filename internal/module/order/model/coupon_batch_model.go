package model

import (
	"context"
	"go_wp/pkg/rls"
	"gorm.io/gorm"
	"time"
)

type CouponBatchEntity struct {
	ID                                string `gorm:"primaryKey"`
	ProjectID, RequestID, Fingerprint string
	TemplateID                        uint64
	Quantity                          int
	Prefix                            string
	OperatorID                        uint64
	CreateTime                        time.Time
}

func (CouponBatchEntity) TableName() string { return "coupon_batches" }

type CouponBatchItemEntity struct {
	ID                 string `gorm:"primaryKey"`
	ProjectID, BatchID string
	CouponID           uint64
	Code, Email        string
}

func (CouponBatchItemEntity) TableName() string { return "coupon_batch_items" }
func (m *CouponModel) BatchByRequestTx(ctx context.Context, tx *gorm.DB, project, request string) (out *CouponBatchEntity, err error) {
	var rows []CouponBatchEntity
	err = tx.WithContext(ctx).Where("project_id = ? AND request_id = ?", project, request).Limit(1).Find(&rows).Error
	if len(rows) > 0 {
		out = &rows[0]
	}
	return
}
func (m *CouponModel) CreateBatchTx(ctx context.Context, tx *gorm.DB, row *CouponBatchEntity, items []CouponBatchItemEntity) error {
	if err := tx.WithContext(ctx).Create(row).Error; err != nil {
		return err
	}
	return tx.WithContext(ctx).Create(&items).Error
}
func (m *CouponModel) ListBatchItemsTx(ctx context.Context, tx *gorm.DB, project, id string) (rows []CouponBatchItemEntity, err error) {
	err = tx.WithContext(ctx).Where("project_id = ? AND batch_id = ?", project, id).Order("code ASC").Find(&rows).Error
	return
}
func (m *CouponModel) ListBatches(ctx context.Context, project, id string) (rows []CouponBatchEntity, err error) {
	err = rls.InProjectScope(ctx, m.db, project, func(tx *gorm.DB) error {
		q := tx.WithContext(ctx).Where("project_id = ?", project)
		if id != "" {
			q = q.Where("id = ?", id)
		}
		return q.Order("create_time DESC, id ASC").Limit(100).Find(&rows).Error
	})
	return
}
func (m *CouponModel) ListBatchItems(ctx context.Context, project, id string) (rows []CouponBatchItemEntity, err error) {
	err = rls.InProjectScope(ctx, m.db, project, func(tx *gorm.DB) error { rows, err = m.ListBatchItemsTx(ctx, tx, project, id); return err })
	return
}

func (m *CouponModel) GetBatchByRequest(ctx context.Context, project, request string) (row *CouponBatchEntity, err error) {
	err = rls.InProjectScope(ctx, m.db, project, func(tx *gorm.DB) error { row, err = m.BatchByRequestTx(ctx, tx, project, request); return err })
	return
}

func (m *CouponModel) CountBatches(ctx context.Context, project string) (count int64, err error) {
	err = rls.InProjectScope(ctx, m.db, project, func(tx *gorm.DB) error {
		return tx.WithContext(ctx).Model(&CouponBatchEntity{}).Where("project_id = ?", project).Count(&count).Error
	})
	return
}
func (m *CouponModel) ListBatchesPage(ctx context.Context, project string, offset, limit int) (rows []CouponBatchEntity, err error) {
	err = rls.InProjectScope(ctx, m.db, project, func(tx *gorm.DB) error {
		return tx.WithContext(ctx).Model(&CouponBatchEntity{}).Where("project_id = ?", project).Order("create_time DESC,id ASC").Offset(offset).Limit(limit).Find(&rows).Error
	})
	return
}
