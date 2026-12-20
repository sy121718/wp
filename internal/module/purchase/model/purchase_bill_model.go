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

// UnpaidBillRow 是账单与累计已付金额（主币种）的 SQL 聚合行，用于应付账龄与未结明细共享查询。
type UnpaidBillRow struct {
	BillEntity
	PaidBase float64 `gorm:"column:paid_base"`
}

func (m *Model) ListBills(ctx context.Context, projectID string, limit, offset int) ([]*BillEntity, error) {
	out := make([]*BillEntity, 0, limit)
	err := rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
		return tx.WithContext(ctx).Model(&BillEntity{}).
			Where("project_id = ?", projectID).
			Order("booked_at DESC, id DESC").
			Limit(limit).Offset(offset).Find(&out).Error
	})
	return out, err
}

// ListBillsByOrder 精确查询关联某采购单的账单（不含冲销），先按工程与 jsonb 成员关系过滤再稳定排序。
func (m *Model) ListBillsByOrder(ctx context.Context, projectID, orderID string) ([]*BillEntity, error) {
	out := make([]*BillEntity, 0)
	err := rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
		return tx.WithContext(ctx).Model(&BillEntity{}).
			Where("project_id = ? AND is_reversal = FALSE AND order_ids @> jsonb_build_array(?::text)", projectID, orderID).
			Order("booked_at DESC, id DESC").
			Find(&out).Error
	})
	return out, err
}

// SumBillBaseByOrder 在数据库侧汇总某采购单关联账单（不含冲销）的主币种金额，无固定行数截断。
func (m *Model) SumBillBaseByOrder(ctx context.Context, projectID, orderID string) (float64, error) {
	var total float64
	err := rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
		return tx.WithContext(ctx).Model(&BillEntity{}).
			Select("COALESCE(SUM(base_amount), 0)").
			Where("project_id = ? AND is_reversal = FALSE AND order_ids @> jsonb_build_array(?::text)", projectID, orderID).
			Scan(&total).Error
	})
	return total, err
}

// ListUnpaidBillsWithPaid 通过单条 GORM 子查询 LEFT JOIN 聚合返回工程下所有未结清的非冲销账单及其累计已付主币种金额。
// 与旧实现相比无 2000/5000 行截断，且应付账龄与未结账单明细共享同一份查询结果。
func (m *Model) ListUnpaidBillsWithPaid(ctx context.Context, projectID string) ([]UnpaidBillRow, error) {
	return m.ListUnpaidBillsWithPaidFiltered(ctx, projectID, "", "")
}

// ListUnpaidBillsWithPaidFiltered 在数据库侧按工程、可选供应商及可选采购单（精确 JSONB 成员或无关联通用账单）
// 过滤未结清的非冲销账单及其累计已付主币种金额，避免先拉全工程再做内存筛选。
func (m *Model) ListUnpaidBillsWithPaidFiltered(ctx context.Context, projectID, sourceID, orderID string) ([]UnpaidBillRow, error) {
	out := make([]UnpaidBillRow, 0)
	err := rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
		paidSub := tx.Session(&gorm.Session{NewDB: true}).WithContext(ctx).
			Model(&PaymentEntity{}).
			Select("bill_id, SUM(CASE WHEN is_reversal THEN -base_amount ELSE base_amount END) AS paid_base").
			Where("project_id = ? AND bill_id IS NOT NULL", projectID).
			Group("bill_id")
		q := tx.Session(&gorm.Session{NewDB: true}).WithContext(ctx).
			Table("inventory_purchase_bills AS b").
			Select("b.*, COALESCE(p.paid_base, 0) AS paid_base").
			Joins("LEFT JOIN (?) AS p ON p.bill_id = b.id", paidSub).
			Where("b.project_id = ? AND b.is_reversal = FALSE AND (b.base_amount - COALESCE(p.paid_base, 0)) > 0", projectID)
		if sourceID != "" {
			q = q.Where("b.source_id = ?", sourceID)
		}
		if orderID != "" {
			q = q.Where("(jsonb_array_length(b.order_ids) = 0 OR b.order_ids @> jsonb_build_array(?::text))", orderID)
		}
		return q.Order("b.booked_at DESC, b.id DESC").Scan(&out).Error
	})
	return out, err
}

func (m *Model) GetBill(ctx context.Context, id, projectID string) (*BillEntity, error) {
	e := &BillEntity{}
	err := rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
		return tx.WithContext(ctx).Model(&BillEntity{}).Where("id = ? AND project_id = ?", id, projectID).First(e).Error
	})
	return e, err
}
