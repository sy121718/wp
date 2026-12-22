package adminmodel

import (
	"context"
	"time"

	"gorm.io/gorm"
)

const tableNameSysRuleAssignment = "sys_rule_assignment"

const (
	AssignmentTargetTypeRole = 1

	AssignmentTargetTypeUser = 2
)

type SysRuleAssignmentEntity struct {
	ID         uint64     `gorm:"column:id;primaryKey"`
	RuleID     uint64     `gorm:"column:rule_id;index"`
	TargetType int        `gorm:"column:target_type;index"`
	TargetID   uint64     `gorm:"column:target_id;index"`
	CreateBy   uint64     `gorm:"column:create_by"`
	CreateTime *time.Time `gorm:"column:create_time"`
}

func (SysRuleAssignmentEntity) TableName() string {
	return tableNameSysRuleAssignment
}

func (e *SysRuleAssignmentEntity) BeforeCreate(tx *gorm.DB) error {
	now := time.Now()
	e.CreateTime = &now
	return nil
}

type SysRuleAssignmentModel struct {
	db *gorm.DB
}

func NewSysRuleAssignmentModel(db *gorm.DB) *SysRuleAssignmentModel {
	return &SysRuleAssignmentModel{db: db}
}

func (m *SysRuleAssignmentModel) DB(ctx context.Context) *gorm.DB {
	return m.db.WithContext(ctx).Model(&SysRuleAssignmentEntity{})
}

func (m *SysRuleAssignmentModel) ListByRuleID(ctx context.Context, ruleID uint64) ([]SysRuleAssignmentEntity, error) {
	var list []SysRuleAssignmentEntity
	err := m.DB(ctx).Where("rule_id = ?", ruleID).Order("id ASC").Find(&list).Error
	return list, err
}

func (m *SysRuleAssignmentModel) ReplaceByRuleID(
	ctx context.Context,
	ruleID uint64,
	entities []SysRuleAssignmentEntity,
) error {
	return m.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		return m.ReplaceByRuleIDTx(ctx, tx, ruleID, entities)
	})
}

// ReplaceByRuleIDTx 在调用方事务内替换规则分配集合。
func (m *SysRuleAssignmentModel) ReplaceByRuleIDTx(
	ctx context.Context,
	tx *gorm.DB,
	ruleID uint64,
	entities []SysRuleAssignmentEntity,
) error {
	if err := tx.WithContext(ctx).Where("rule_id = ?", ruleID).Delete(&SysRuleAssignmentEntity{}).Error; err != nil {
		return err
	}
	if len(entities) == 0 {
		return nil
	}
	return tx.WithContext(ctx).Create(&entities).Error
}

func (m *SysRuleAssignmentModel) DeleteByRuleID(ctx context.Context, ruleID uint64) error {
	return m.DB(ctx).Where("rule_id = ?", ruleID).Delete(&SysRuleAssignmentEntity{}).Error
}

func (m *SysRuleAssignmentModel) DeleteByRuleIDTx(ctx context.Context, tx *gorm.DB, ruleID uint64) error {
	return tx.WithContext(ctx).Model(&SysRuleAssignmentEntity{}).
		Where("rule_id = ?", ruleID).Delete(&SysRuleAssignmentEntity{}).Error
}

// CountByRuleIDs 批量统计每条规则被分配给了多少个对象（角色 / 用户）。
func (m *SysRuleAssignmentModel) CountByRuleIDs(ctx context.Context, ids []uint64) (map[uint64]int, error) {
	out := make(map[uint64]int, len(ids))
	if len(ids) == 0 {
		return out, nil
	}
	type row struct {
		RuleID uint64
		N      int
	}
	var rows []row
	if err := m.DB(ctx).Select("rule_id, COUNT(*) AS n").
		Where("rule_id IN ?", ids).Group("rule_id").Scan(&rows).Error; err != nil {
		return nil, err
	}
	for _, r := range rows {
		out[r.RuleID] = r.N
	}
	return out, nil
}
