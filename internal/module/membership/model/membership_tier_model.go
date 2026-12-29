package membershipmodel

import (
	"context"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type TierEntity struct {
	ID        int64  `gorm:"column:id;primaryKey"`
	ProjectID string `gorm:"column:project_id"`
	Name      string `gorm:"column:name"`

	SortOrder int `gorm:"column:sort_order"`

	ThresholdAmount int64      `gorm:"column:threshold_amount"`
	ThresholdOrders int64      `gorm:"column:threshold_orders"`
	WindowDays      int        `gorm:"column:window_days"`
	RuleMode        string     `gorm:"column:rule_mode"`
	AutoUpgrade     bool       `gorm:"column:auto_upgrade"`
	ValidityDays    int        `gorm:"column:validity_days"`
	DowngradePolicy string     `gorm:"column:downgrade_policy"`
	IsDefault       bool       `gorm:"column:is_default"`
	Remark          string     `gorm:"column:remark"`
	CreateTime      time.Time  `gorm:"column:create_time"`
	UpdateTime      time.Time  `gorm:"column:update_time"`
	DeletedAt       *time.Time `gorm:"column:deleted_at"`
	FreeShipping    *bool      `gorm:"column:free_shipping"`
	DiscountPercent *int16     `gorm:"column:discount_percent"`
}

func (TierEntity) TableName() string { return "membership_tiers" }

func (m *Model) ListTiers(ctx context.Context, projectID string) (list []*TierEntity, err error) {
	err = m.TransactionScoped(ctx, projectID, func(tx *gorm.DB) error {
		var ierr error
		list, ierr = m.ListTiersTx(ctx, tx, projectID)
		return ierr
	})
	return list, err
}

func (m *Model) ListTiersTx(ctx context.Context, tx *gorm.DB, projectID string) (list []*TierEntity, err error) {
	err = tx.WithContext(ctx).Model(&TierEntity{}).
		Where("project_id = ? AND deleted_at IS NULL", projectID).
		Order("sort_order DESC, is_default ASC, id ASC").
		Find(&list).Error
	return list, err
}

// LockTiersTx 串行化同工程重算，并保持等级优先级与名单读取一致。
func (m *Model) LockTiersTx(ctx context.Context, tx *gorm.DB, projectID string) ([]*TierEntity, error) {
	return m.ListTiersTx(ctx, tx.Clauses(clause.Locking{Strength: "UPDATE"}), projectID)
}

// AssessmentTiersTx 共享锁保护评估期间的等级配置，允许不同客户并发评估。
func (m *Model) AssessmentTiersTx(ctx context.Context, tx *gorm.DB, projectID string) ([]*TierEntity, error) {
	return m.ListTiersTx(ctx, tx.Clauses(clause.Locking{Strength: "SHARE"}), projectID)
}

func (m *Model) GetTier(ctx context.Context, projectID string, tierID int64) (e *TierEntity, err error) {
	err = m.TransactionScoped(ctx, projectID, func(tx *gorm.DB) error {
		var ierr error
		e, ierr = m.GetTierTx(ctx, tx, projectID, tierID)
		return ierr
	})
	return e, err
}

func (m *Model) GetTierTx(ctx context.Context, tx *gorm.DB, projectID string, tierID int64) (e *TierEntity, err error) {
	var row TierEntity
	if err = tx.WithContext(ctx).Model(&TierEntity{}).
		Where("id = ? AND project_id = ? AND deleted_at IS NULL", tierID, projectID).
		First(&row).Error; err != nil {
		return nil, err
	}
	return &row, nil
}

func (m *Model) GetTierForUpdateTx(ctx context.Context, tx *gorm.DB, projectID string, tierID int64) (e *TierEntity, err error) {
	var row TierEntity
	if err = tx.WithContext(ctx).Clauses(clause.Locking{Strength: "UPDATE"}).Model(&TierEntity{}).
		Where("id = ? AND project_id = ? AND deleted_at IS NULL", tierID, projectID).
		First(&row).Error; err != nil {
		return nil, err
	}
	return &row, nil
}

func (m *Model) GetDefaultTierTx(ctx context.Context, tx *gorm.DB, projectID string) (e *TierEntity, err error) {
	var row TierEntity
	if err = tx.WithContext(ctx).Model(&TierEntity{}).
		Where("project_id = ? AND is_default AND deleted_at IS NULL", projectID).
		First(&row).Error; err != nil {
		return nil, err
	}
	return &row, nil
}

func (m *Model) CreateTierTx(ctx context.Context, tx *gorm.DB, e *TierEntity) error {
	return tx.WithContext(ctx).Model(&TierEntity{}).Create(e).Error
}

// ReplaceTierTx 按完整等级事实替换固定业务列；不暴露任意字段更新。
func (m *Model) ReplaceTierTx(ctx context.Context, tx *gorm.DB, e *TierEntity) (int64, error) {
	e.UpdateTime = time.Now()
	res := tx.WithContext(ctx).Model(&TierEntity{}).
		Where("id = ? AND project_id = ? AND deleted_at IS NULL", e.ID, e.ProjectID).
		Select("name", "sort_order", "threshold_amount", "threshold_orders", "window_days", "rule_mode",
			"auto_upgrade", "validity_days", "downgrade_policy", "is_default", "remark",
			"free_shipping", "discount_percent", "update_time").Updates(e)
	return res.RowsAffected, res.Error
}

// UpdateTierEntitlementsTx 一次替换两列，显式选中列才能把已清空的权益写成 NULL。
func (m *Model) UpdateTierEntitlementsTx(ctx context.Context, tx *gorm.DB, tier *TierEntity) error {
	tier.UpdateTime = time.Now()
	res := tx.WithContext(ctx).Model(&TierEntity{}).
		Where("id = ? AND project_id = ? AND deleted_at IS NULL", tier.ID, tier.ProjectID).
		Select("free_shipping", "discount_percent", "update_time").Updates(tier)
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected != 1 {
		return gorm.ErrRecordNotFound
	}
	return nil
}

func (m *Model) DemoteDefaultTx(ctx context.Context, tx *gorm.DB, projectID string, excludeID int64) (int64, error) {
	res := tx.WithContext(ctx).Model(&TierEntity{}).Where("project_id=? AND is_default AND deleted_at IS NULL AND id<>?", projectID, excludeID).Updates(map[string]any{"is_default": false, "auto_upgrade": false, "update_time": time.Now()})
	return res.RowsAffected, res.Error
}

func (m *Model) SoftDeleteTierTx(ctx context.Context, tx *gorm.DB, projectID string, tierID int64) (int64, error) {
	res := tx.WithContext(ctx).Model(&TierEntity{}).
		Where("id = ? AND project_id = ? AND deleted_at IS NULL", tierID, projectID).
		Updates(map[string]any{"deleted_at": time.Now(), "update_time": time.Now()})
	return res.RowsAffected, res.Error
}

func (m *Model) CountByNameTx(ctx context.Context, tx *gorm.DB, projectID, name string, excludeID int64) (int64, error) {
	var n int64
	q := tx.WithContext(ctx).Model(&TierEntity{}).
		Where("project_id = ? AND name = ? AND deleted_at IS NULL", projectID, name)
	if excludeID > 0 {
		q = q.Where("id <> ?", excludeID)
	}
	err := q.Count(&n).Error
	return n, err
}

func (m *Model) CountDefaultTx(ctx context.Context, tx *gorm.DB, projectID string, excludeID int64) (int64, error) {
	var n int64
	q := tx.WithContext(ctx).Model(&TierEntity{}).
		Where("project_id = ? AND is_default AND deleted_at IS NULL", projectID)
	if excludeID > 0 {
		q = q.Where("id <> ?", excludeID)
	}
	err := q.Count(&n).Error
	return n, err
}
