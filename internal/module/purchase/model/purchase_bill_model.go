package purchasemodel

import (
	"context"
	"time"

	"gorm.io/gorm"

	"go_wp/pkg/rls"
)

// BillEntity 是 inventory_purchase_bills 的一行（记账即冻结）。
type BillEntity struct {
	ID            string     `gorm:"column:id;primaryKey"`
	ProjectID     string     `gorm:"column:project_id;not null"`
	BillNo        string     `gorm:"column:bill_no;not null"`
	SourceID      string     `gorm:"column:source_id;not null"`
	Currency      string     `gorm:"column:currency;not null"`
	Amount        float64    `gorm:"column:amount;not null"`
	FXRate        *float64   `gorm:"column:fx_rate"`
	FXRateID      *int64     `gorm:"column:fx_rate_id"`
	BaseAmount    float64    `gorm:"column:base_amount;not null"`
	BookedAt      time.Time  `gorm:"column:booked_at;not null"`
	DueAt         *time.Time `gorm:"column:due_at"`
	OrderIDs      string     `gorm:"column:order_ids;not null"`
	AttachmentIDs string     `gorm:"column:attachment_ids;not null"`
	ReversalOf    *string    `gorm:"column:reversal_of"`
	IsReversal    bool       `gorm:"column:is_reversal;not null"`
	Remark        string     `gorm:"column:remark;not null"`
	OperatorID    string     `gorm:"column:operator_id;not null"`
	OperatorName  string     `gorm:"column:operator_name;not null"`
	FrozenAt      *time.Time `gorm:"column:frozen_at"`
	CreateTime    time.Time  `gorm:"column:create_time;not null"`
}

func (BillEntity) TableName() string { return "inventory_purchase_bills" }

func (m *Model) InsertBillTx(ctx context.Context, tx *gorm.DB, e *BillEntity) error {
	return tx.WithContext(ctx).Create(e).Error
}

func (m *Model) ListBills(ctx context.Context, projectID string, limit, offset int) ([]*BillEntity, error) {
	out := make([]*BillEntity, 0, limit)
	err := rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
		return tx.WithContext(ctx).Model(&BillEntity{}).
			Where("project_id = ?", projectID).Order("booked_at DESC").Limit(limit).Offset(offset).Find(&out).Error
	})
	return out, err
}

func (m *Model) GetBill(ctx context.Context, id, projectID string) (*BillEntity, error) {
	e := &BillEntity{}
	err := rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
		return tx.WithContext(ctx).Model(&BillEntity{}).Where("id = ?", id).First(e).Error
	})
	return e, err
}
