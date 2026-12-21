package purchasemodel

import (
	"context"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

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

// UnpaidBillRow 是账单与累计核销本金（账单原币）的聚合行。
type UnpaidBillRow struct {
	BillEntity
	PaidAmount       float64 `gorm:"column:paid_amount"`
	LegacyPaidAmount float64 `gorm:"column:legacy_paid_amount"`
	PaidBookBase     float64 `gorm:"column:paid_book_base"`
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

// ListUnpaidBillsWithPaid 返回未结清的非冲销账单，应付账龄与未结明细共享该聚合结果。
func (m *Model) ListUnpaidBillsWithPaid(ctx context.Context, projectID string) ([]UnpaidBillRow, error) {
	return m.ListUnpaidBillsWithPaidFiltered(ctx, projectID, "", "")
}

// ListUnpaidBillsWithPaidFiltered 在数据库侧按工程、可选供应商及可选采购单（精确 JSONB 成员或无关联通用账单）
// 过滤未结清的非冲销账单，再聚合各账单核销本金，不依赖历史汇兑差额字段。
func (m *Model) ListUnpaidBillsWithPaidFiltered(ctx context.Context, projectID, sourceID, orderID string) ([]UnpaidBillRow, error) {
	out := make([]UnpaidBillRow, 0)
	err := rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
		q := billsWithAppliedPayments(tx.WithContext(ctx), projectID).
			Having("b.amount > " + billAppliedTotal)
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

// 新付款直接累计已冻结的账单原币核销；历史付款缺失该事实时沿用原口径。
// 冲销行保存正数，在汇总时取负；历史折算按账单币种的分位归一。
const (
	paymentSign       = `(CASE WHEN p.is_reversal THEN -1 ELSE 1 END)`
	legacyBillApplied = `CASE WHEN p.currency = b.currency THEN p.amount
		ELSE p.base_amount * b.amount / NULLIF(b.base_amount, 0) END`
	billAppliedTotal   = `COALESCE(ROUND(SUM(` + paymentSign + ` * COALESCE(p.bill_applied_amount, ` + legacyBillApplied + `)), 2), 0)`
	legacyAppliedTotal = `COALESCE(ROUND(SUM(` + paymentSign + ` * (` + legacyBillApplied + `))
		FILTER (WHERE p.bill_applied_amount IS NULL), 2), 0)`
	// 新记录的实付减当时汇兑差，等于实际入账本金。冲销的汇兑差已带负号。
	billPaidBookBase = `COALESCE(SUM(` + paymentSign + ` * p.base_amount - p.fx_diff_base)
		FILTER (WHERE p.bill_applied_amount IS NOT NULL), 0)`
)

func billsWithAppliedPayments(tx *gorm.DB, projectID string) *gorm.DB {
	return tx.Table("inventory_purchase_bills AS b").
		Select("b.*, "+billAppliedTotal+" AS paid_amount, "+legacyAppliedTotal+" AS legacy_paid_amount, "+billPaidBookBase+" AS paid_book_base").
		Joins("LEFT JOIN inventory_purchase_payments AS p ON p.project_id = b.project_id AND p.bill_id = b.id").
		Where("b.project_id = ? AND b.is_reversal = FALSE", projectID).Group("b.id")
}

// LockBillTx 串行化同一账单的付款；调用方须在工程事务中使用。
func (m *Model) LockBillTx(ctx context.Context, tx *gorm.DB, projectID, billID string) error {
	return tx.WithContext(ctx).Select("id").Clauses(clause.Locking{Strength: "UPDATE"}).
		Where("project_id = ? AND id = ? AND is_reversal = FALSE", projectID, billID).First(&BillEntity{}).Error
}

// BillWithAppliedPaymentsTx 在锁定账单后读取最新实核销总额，不隐藏已结清账单。
func (m *Model) BillWithAppliedPaymentsTx(ctx context.Context, tx *gorm.DB, projectID, billID string) (*UnpaidBillRow, error) {
	row := &UnpaidBillRow{}
	err := billsWithAppliedPayments(tx.WithContext(ctx), projectID).Where("b.id = ?", billID).Scan(row).Error
	return row, err
}

func (m *Model) GetBill(ctx context.Context, id, projectID string) (*BillEntity, error) {
	e := &BillEntity{}
	err := rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
		return tx.WithContext(ctx).Model(&BillEntity{}).Where("id = ? AND project_id = ?", id, projectID).First(e).Error
	})
	return e, err
}
