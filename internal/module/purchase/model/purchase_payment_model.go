package purchasemodel

import (
	"context"
	"time"

	"gorm.io/gorm"

	"go_wp/pkg/rls"
)

// PaymentEntity 是 inventory_purchase_payments 的一行（记账即冻结）。
type PaymentEntity struct {
	ID            string     `gorm:"column:id;primaryKey"`
	ProjectID     string     `gorm:"column:project_id;not null"`
	PaymentNo     string     `gorm:"column:payment_no;not null"`
	SourceID      string     `gorm:"column:source_id;not null"`
	BillID        *string    `gorm:"column:bill_id"`
	OrderIDs      string     `gorm:"column:order_ids;not null"`
	Currency      string     `gorm:"column:currency;not null"`
	Amount        float64    `gorm:"column:amount;not null"`
	FXRate        *float64   `gorm:"column:fx_rate"`
	FXRateID      *int64     `gorm:"column:fx_rate_id"`
	BaseAmount    float64    `gorm:"column:base_amount;not null"`
	FXDiffBase    float64    `gorm:"column:fx_diff_base;not null"`
	Method        string     `gorm:"column:method;not null"`
	PaidAt        time.Time  `gorm:"column:paid_at;not null"`
	AttachmentIDs string     `gorm:"column:attachment_ids;not null"`
	ReversalOf    *string    `gorm:"column:reversal_of"`
	IsReversal    bool       `gorm:"column:is_reversal;not null"`
	Remark        string     `gorm:"column:remark;not null"`
	OperatorID    string     `gorm:"column:operator_id;not null"`
	OperatorName  string     `gorm:"column:operator_name;not null"`
	FrozenAt      *time.Time `gorm:"column:frozen_at"`
	CreateTime    time.Time  `gorm:"column:create_time;not null"`
}

func (PaymentEntity) TableName() string { return "inventory_purchase_payments" }

func (m *Model) InsertPaymentTx(ctx context.Context, tx *gorm.DB, e *PaymentEntity) error {
	return tx.WithContext(ctx).Create(e).Error
}

func (m *Model) ListPayments(ctx context.Context, projectID string, limit, offset int) ([]*PaymentEntity, error) {
	out := make([]*PaymentEntity, 0, limit)
	err := rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
		return tx.WithContext(ctx).Model(&PaymentEntity{}).
			Where("project_id = ?", projectID).Order("paid_at DESC").Limit(limit).Offset(offset).Find(&out).Error
	})
	return out, err
}
