package model

import (
	"context"
	"time"

	"gorm.io/gorm"

	json "go_wp/pkg/jsonx"
	"go_wp/pkg/rls"
)

// FeeEntity 是 order_fees 的一行。
type FeeEntity struct {
	ID           string    `gorm:"column:id;primaryKey"`
	ProjectID    string    `gorm:"column:project_id;not null"`
	OrderID      uint64    `gorm:"column:order_id;not null"`
	Kind         string    `gorm:"column:kind;not null"`
	Currency     string    `gorm:"column:currency;not null"`
	FXRate       *float64  `gorm:"column:fx_rate"`
	FXRateID     *int64    `gorm:"column:fx_rate_id"`
	Amount       int64     `gorm:"column:amount;not null"`
	BaseAmount   int64     `gorm:"column:base_amount;not null"`
	Reason       string    `gorm:"column:reason;not null"`
	OperatorID   string    `gorm:"column:operator_id;not null"`
	OperatorName string    `gorm:"column:operator_name;not null"`
	CreateTime   time.Time `gorm:"column:create_time;not null"`
}

func (FeeEntity) TableName() string { return "order_fees" }

// InsertFeeTx 记一笔订单费用。
func (m *OrderModel) InsertFeeTx(ctx context.Context, tx *gorm.DB, e *FeeEntity) error {
	if err := rls.ScopeTx(tx, e.ProjectID); err != nil {
		return err
	}
	return tx.WithContext(ctx).Create(e).Error
}

// HasReturnRefundTx 核实已退款订单是否已有对应退货单的退款流水。
func (m *OrderModel) HasReturnRefundTx(ctx context.Context, tx *gorm.DB, rt *ReturnEntity) (bool, error) {
	if err := rls.ScopeTx(tx, rt.ProjectID); err != nil {
		return false, err
	}
	var n int64
	err := tx.WithContext(ctx).Model(&FeeEntity{}).
		Where("project_id = ? AND order_id = ? AND kind = ? AND reason = ? AND amount = ?", rt.ProjectID, rt.OrderID, "refund", rt.ReturnNo, rt.RefundAmount).
		Count(&n).Error
	return n == 1, err
}

// ListFees 列订单费用。
func (m *OrderModel) ListFees(ctx context.Context, projectID string, orderID uint64) ([]*FeeEntity, error) {
	out := make([]*FeeEntity, 0, 4)
	err := rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
		return tx.WithContext(ctx).Model(&FeeEntity{}).
			Where("project_id = ? AND order_id = ?", projectID, orderID).
			Order("create_time ASC, id ASC").Find(&out).Error
	})
	return out, err
}

// SumFeesByKindTx 在事务中按费用类型汇总主币种金额。
func (m *OrderModel) SumFeesByKindTx(ctx context.Context, tx *gorm.DB, projectID string, orderID uint64) (map[string]int64, error) {
	out := map[string]int64{}
	var rows []struct {
		Kind       string `gorm:"column:kind"`
		BaseAmount int64  `gorm:"column:base_amount"`
	}
	if err := rls.ScopeTx(tx, projectID); err != nil {
		return nil, err
	}
	err := tx.WithContext(ctx).Model(&FeeEntity{}).
		Select("kind, SUM(base_amount) AS base_amount").
		Where("project_id = ? AND order_id = ?", projectID, orderID).
		Group("kind").Scan(&rows).Error
	for _, r := range rows {
		out[r.Kind] = r.BaseAmount
	}
	return out, err
}

// PostAdjustmentEntity 是 order_post_adjustments 的一行（追加式）。
type PostAdjustmentEntity struct {
	ID                 string          `gorm:"column:id;primaryKey"`
	ProjectID          string          `gorm:"column:project_id;not null"`
	OrderID            uint64          `gorm:"column:order_id;not null"`
	Kind               string          `gorm:"column:kind;not null"`
	Currency           string          `gorm:"column:currency;not null"`
	FXRate             *float64        `gorm:"column:fx_rate"`
	FXRateID           *int64          `gorm:"column:fx_rate_id"`
	Amount             int64           `gorm:"column:amount;not null"`
	BaseAmount         int64           `gorm:"column:base_amount;not null"`
	Reason             string          `gorm:"column:reason;not null"`
	VoucherAttachments json.RawMessage `gorm:"column:voucher_attachment_ids;type:jsonb;not null"`
	AdjustDay          string          `gorm:"column:adjust_day;not null"`
	OperatorID         string          `gorm:"column:operator_id;not null"`
	OperatorName       string          `gorm:"column:operator_name;not null"`
	CreateTime         time.Time       `gorm:"column:create_time;not null"`
}

func (PostAdjustmentEntity) TableName() string { return "order_post_adjustments" }

// InsertPostAdjustmentTx 纪一笔完结后调整单。
func (m *OrderModel) InsertPostAdjustmentTx(ctx context.Context, tx *gorm.DB, e *PostAdjustmentEntity) error {
	if err := rls.ScopeTx(tx, e.ProjectID); err != nil {
		return err
	}
	return tx.WithContext(ctx).Create(e).Error
}

// ListPostAdjustments 列完结后调整单。
func (m *OrderModel) ListPostAdjustments(ctx context.Context, projectID string, orderID uint64) ([]*PostAdjustmentEntity, error) {
	out := make([]*PostAdjustmentEntity, 0, 4)
	err := rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
		return tx.WithContext(ctx).Model(&PostAdjustmentEntity{}).
			Where("project_id = ? AND order_id = ?", projectID, orderID).
			Order("adjust_day ASC, id ASC").Find(&out).Error
	})
	return out, err
}

// SumPostAdjustmentsByKind 汇总完结后调整单。
func (m *OrderModel) SumPostAdjustmentsByKind(ctx context.Context, projectID string, orderID uint64) (map[string]int64, error) {
	out := map[string]int64{}
	var rows []struct {
		Kind       string `gorm:"column:kind"`
		BaseAmount int64  `gorm:"column:base_amount"`
	}
	err := rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
		return tx.WithContext(ctx).Model(&PostAdjustmentEntity{}).
			Select("kind, SUM(base_amount) AS base_amount").
			Where("project_id = ? AND order_id = ?", projectID, orderID).
			Group("kind").Scan(&rows).Error
	})
	for _, r := range rows {
		out[r.Kind] = r.BaseAmount
	}
	return out, err
}

// ItemReplacementEntity 是 order_item_replacements 的一行（追加防改删）。
type ItemReplacementEntity struct {
	ID                   string          `gorm:"column:id;primaryKey"`
	ProjectID            string          `gorm:"column:project_id;not null"`
	OrderID              uint64          `gorm:"column:order_id;not null"`
	OrderItemID          *uint64         `gorm:"column:order_item_id"`
	OldProductID         *string         `gorm:"column:old_product_id"`
	OldVariantID         *string         `gorm:"column:old_variant_id"`
	OldSKUCode           string          `gorm:"column:old_sku_code;not null"`
	NewProductID         string          `gorm:"column:new_product_id"`
	NewVariantID         string          `gorm:"column:new_variant_id"`
	NewSKUCode           string          `gorm:"column:new_sku_code;not null"`
	Quantity             int             `gorm:"column:quantity;not null"`
	Reason               string          `gorm:"column:reason;not null"`
	VoucherAttachmentIDs json.RawMessage `gorm:"column:voucher_attachment_ids;type:jsonb;not null"`
	OperatorID           string          `gorm:"column:operator_id;not null"`
	OperatorName         string          `gorm:"column:operator_name;not null"`
	CreateTime           time.Time       `gorm:"column:create_time;not null"`
}

func (ItemReplacementEntity) TableName() string { return "order_item_replacements" }

// SumOrderCommittedRefundTx 在事务中汇总某订单已入账（order_fees + order_post_adjustments）及进行中售后单的累计退款金额（订单原币种分）。
func (m *OrderModel) SumOrderCommittedRefundTx(ctx context.Context, tx *gorm.DB, projectID string, orderID uint64) (int64, error) {
	if err := rls.ScopeTx(tx, projectID); err != nil {
		return 0, err
	}
	var feeSum, postSum, activeReturnSum int64
	if err := tx.WithContext(ctx).Model(&FeeEntity{}).
		Select("COALESCE(SUM(amount), 0)").
		Where("project_id = ? AND order_id = ? AND kind = ?", projectID, orderID, "refund").
		Scan(&feeSum).Error; err != nil {
		return 0, err
	}
	if err := tx.WithContext(ctx).Model(&PostAdjustmentEntity{}).
		Select("COALESCE(SUM(amount), 0)").
		Where("project_id = ? AND order_id = ? AND kind = ?", projectID, orderID, "refund").
		Scan(&postSum).Error; err != nil {
		return 0, err
	}
	if err := tx.WithContext(ctx).Model(&ReturnEntity{}).
		Select("COALESCE(SUM(refund_amount), 0)").
		Where("project_id = ? AND order_id = ? AND status IN ?", projectID, orderID, []string{
			ReturnStatusRequested, ReturnStatusApproved, ReturnStatusReceived,
		}).
		Scan(&activeReturnSum).Error; err != nil {
		return 0, err
	}
	return feeSum + postSum + activeReturnSum, nil
}

// InsertItemReplacementTx 追加换品留痕。
func (m *OrderModel) InsertItemReplacementTx(ctx context.Context, tx *gorm.DB, e *ItemReplacementEntity) error {
	if err := rls.ScopeTx(tx, e.ProjectID); err != nil {
		return err
	}
	return tx.WithContext(ctx).Create(e).Error
}
