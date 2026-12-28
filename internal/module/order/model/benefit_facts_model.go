package model

import (
	"context"
	"errors"
	"go_wp/pkg/database"
	"go_wp/pkg/rls"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
	"strconv"
	"time"
)

type BenefitFactEntity struct {
	ConsumerMask                                        int64
	OrderID                                             uint64
	ProjectID, SourceSiteID                             string
	AuthenticatedUserID                                 uint64
	ActorHash, AcquisitionID, OrderNo, Status, Currency string
	Basis, Total, Refunded                              int64
	PaidAt                                              *time.Time
	Revision                                            int64
	CreateTime, UpdateTime                              time.Time
}

func (BenefitFactEntity) TableName() string { return "order_benefit_facts" }
func (m *OrderModel) GetBenefitOrderHeadTx(ctx context.Context, tx *gorm.DB, id uint64) (*OrderEntity, error) {
	var row OrderEntity
	err := tx.WithContext(ctx).Where("id=?", id).First(&row).Error
	return &row, err
}
func (m *OrderModel) CreateBenefitFactTx(ctx context.Context, tx *gorm.DB, row *BenefitFactEntity) error {
	return tx.WithContext(ctx).Create(row).Error
}
func (m *OrderModel) GetBenefitFactTx(ctx context.Context, tx *gorm.DB, project string, id uint64) (*BenefitFactEntity, error) {
	var row BenefitFactEntity
	err := tx.WithContext(ctx).Where("project_id=? AND order_id=?", project, id).First(&row).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	return &row, err
}
func (m *OrderModel) ReplaceBenefitFactTx(ctx context.Context, tx *gorm.DB, row *BenefitFactEntity) error {
	return tx.WithContext(ctx).Model(&BenefitFactEntity{}).Where("project_id=? AND order_id=?", row.ProjectID, row.OrderID).Select("order_no", "status", "currency", "basis", "total", "refunded", "paid_at", "revision", "update_time").Updates(row).Error
}
func (m *OrderModel) ListBenefitFacts(ctx context.Context, project string, after uint64, limit int) ([]BenefitFactEntity, error) {
	var rows []BenefitFactEntity
	err := rls.InProjectScope(ctx, m.db, project, func(tx *gorm.DB) error {
		return tx.WithContext(ctx).Where("project_id=? AND order_id>?", project, after).Order("order_id ASC").Limit(limit).Find(&rows).Error
	})
	return rows, err
}

// SumAppliedBenefitRefundTx 只统计已落账的原币退款，不把待处理退款申请当作已退。
func (m *OrderModel) SumAppliedBenefitRefundTx(ctx context.Context, tx *gorm.DB, project string, id uint64) (int64, error) {
	var fee, post int64
	if err := tx.WithContext(ctx).Model(&FeeEntity{}).Select("COALESCE(SUM(amount),0)").Where("project_id=? AND order_id=? AND kind='refund'", project, id).Scan(&fee).Error; err != nil {
		return 0, err
	}
	if err := tx.WithContext(ctx).Model(&PostAdjustmentEntity{}).Select("COALESCE(SUM(amount),0)").Where("project_id=? AND order_id=? AND kind='refund'", project, id).Scan(&post).Error; err != nil {
		return 0, err
	}
	return fee + post, nil
}

type BenefitVersion struct {
	OrderID  uint64
	Revision int64
}

func benefitRevisionColumn(consumer string) string {
	if consumer == "loyalty" {
		return "loyalty_revision"
	}
	return "affiliate_revision"
}
func (m *OrderModel) PendingBenefitFacts(ctx context.Context, project, consumer string, sites []string, mask int64, limit int) ([]BenefitFactEntity, error) {
	var rows []BenefitFactEntity
	column := benefitRevisionColumn(consumer)
	err := rls.InProjectScope(ctx, m.db, project, func(tx *gorm.DB) error {
		return tx.WithContext(ctx).Where("project_id=? AND source_site_id IN ? AND (consumer_mask & ?) <> 0", project, sites, mask).Where(column + " < revision").Order("order_id ASC").Limit(limit).Find(&rows).Error
	})
	return rows, err
}
func (m *OrderModel) ConfirmBenefitFacts(ctx context.Context, project, consumer string, versions []BenefitVersion) error {
	pairs := make([][]any, len(versions))
	for i, v := range versions {
		pairs[i] = []any{v.OrderID, v.Revision}
	}
	return rls.InProjectScope(ctx, m.db, project, func(tx *gorm.DB) error {
		return tx.WithContext(ctx).Model(&BenefitFactEntity{}).Where("project_id=?", project).Where("(order_id,revision) IN ?", pairs).UpdateColumn(benefitRevisionColumn(consumer), gorm.Expr("revision")).Error
	})
}

// LockBenefitFactsTx 保护当前对账或兑换事务的源事实，退款更新会在本次事务之后生效。
func (m *OrderModel) LockBenefitFactsTx(ctx context.Context, tx *gorm.DB, project string, ids []uint64) ([]BenefitFactEntity, error) {
	values := make(database.TextArray, len(ids))
	for i, id := range ids {
		values[i] = strconv.FormatUint(id, 10)
	}
	var rows []BenefitFactEntity
	err := tx.WithContext(ctx).Clauses(clause.Locking{Strength: "SHARE"}).Where("project_id=? AND order_id=ANY(?::bigint[])", project, values).Order("order_id").Find(&rows).Error
	return rows, err
}
