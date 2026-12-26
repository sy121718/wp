package adminmodel

import (
	"context"
	"database/sql"
	"go_wp/pkg/database"
	"go_wp/pkg/pagination"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

const tableNameSysRule = "sys_rule"

const (
	RuleStatusDisabled = 0

	RuleStatusEnabled = 1
)

type SysRuleEntity struct {
	ID       uint64 `gorm:"column:id;primaryKey"`
	RuleName string `gorm:"column:rule_name"`
	Domain   string `gorm:"column:domain;index"`
	Config   string `gorm:"column:config"`

	Status     int        `gorm:"column:status;index"`
	Remark     *string    `gorm:"column:remark"`
	CreateBy   uint64     `gorm:"column:create_by"`
	CreateTime *time.Time `gorm:"column:create_time"`
	UpdateBy   uint64     `gorm:"column:update_by"`
	UpdateTime *time.Time `gorm:"column:update_time"`
}

func (SysRuleEntity) TableName() string {
	return tableNameSysRule
}

func (e *SysRuleEntity) BeforeCreate(tx *gorm.DB) error {
	now := time.Now()
	e.CreateTime = &now
	e.UpdateTime = &now
	return nil
}

func (e *SysRuleEntity) BeforeUpdate(tx *gorm.DB) error {
	now := time.Now()
	e.UpdateTime = &now
	return nil
}

type SysRuleModel struct {
	db *gorm.DB
}

func NewSysRuleModel(db *gorm.DB) *SysRuleModel {
	return &SysRuleModel{db: db}
}

func (m *SysRuleModel) DB(ctx context.Context) *gorm.DB {
	return m.db.WithContext(ctx).Model(&SysRuleEntity{})
}

func (m *SysRuleModel) GetByID(ctx context.Context, id uint64) (*SysRuleEntity, error) {
	var entity SysRuleEntity
	err := m.DB(ctx).Where("id = ?", id).First(&entity).Error
	if err != nil {
		if err == gorm.ErrRecordNotFound {
			return nil, nil
		}
		return nil, err
	}
	return &entity, nil
}

func (m *SysRuleModel) Create(ctx context.Context, e *SysRuleEntity) error {
	return m.DB(ctx).Create(e).Error
}

func (m *SysRuleModel) Update(ctx context.Context, e *SysRuleEntity) error {
	return m.DB(ctx).
		Where("id = ?", e.ID).
		Select("rule_name", "domain", "config", "status", "remark", "update_by", "update_time").
		Updates(e).Error
}

func (m *SysRuleModel) DeleteByIDs(ctx context.Context, ids []uint64) (int64, error) {
	result := m.DB(ctx).Where("id IN ?", ids).Delete(&SysRuleEntity{})
	return result.RowsAffected, result.Error
}

func (m *SysRuleModel) Transaction(ctx context.Context, fn func(tx *gorm.DB) error) error {
	_, err := database.WithTx(ctx, m.db, func(tx *gorm.DB) (struct{}, error) {
		return struct{}{}, fn(tx)
	})
	return err
}

func (m *SysRuleModel) LockByIDsTx(ctx context.Context, tx *gorm.DB, ids []uint64) ([]SysRuleEntity, error) {
	list := make([]SysRuleEntity, 0, len(ids))
	if len(ids) == 0 {
		return list, nil
	}
	err := tx.WithContext(ctx).Model(&SysRuleEntity{}).
		Clauses(clause.Locking{Strength: "UPDATE"}).
		Where("id IN ?", ids).Order("id ASC").Find(&list).Error
	return list, err
}

func (m *SysRuleModel) DeleteByIDsTx(ctx context.Context, tx *gorm.DB, ids []uint64) (int64, error) {
	if len(ids) == 0 {
		return 0, nil
	}
	result := tx.WithContext(ctx).Model(&SysRuleEntity{}).Where("id IN ?", ids).Delete(&SysRuleEntity{})
	return result.RowsAffected, result.Error
}

// RuleListFilter 是数据规则列表的筛选条件。
type RuleListFilter struct {
	Domain string
	Status *int
}

func (m *SysRuleModel) filteredList(ctx context.Context, f RuleListFilter) *gorm.DB {
	query := m.DB(ctx)
	if f.Domain != "" {
		query = query.Where("domain = ?", f.Domain)
	}
	if f.Status != nil {
		query = query.Where("status = ?", *f.Status)
	}
	return query
}

func (m *SysRuleModel) ListPage(ctx context.Context, f RuleListFilter, resolve pagination.Range) ([]SysRuleEntity, int64, error) {
	q := m.filteredList(ctx, f)
	var total int64
	if err := q.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	if total == 0 {
		return nil, 0, nil
	}
	offset, limit := resolve(total)
	var rows []SysRuleEntity
	err := q.Order("id DESC").Offset(offset).Limit(limit).Find(&rows).Error
	return rows, total, err
}

// RuleSnapshotRow 是「规则 + 可选分配」扁平行，供数据权限快照一次性读出来。
//
// 分配侧列为空表示这条规则没有任何分配（LEFT JOIN 的补空行）。
type RuleSnapshotRow struct {
	ID         uint64  `gorm:"column:id"`
	Domain     string  `gorm:"column:domain"`
	Config     string  `gorm:"column:config"`
	TargetType *int    `gorm:"column:target_type"`
	TargetID   *uint64 `gorm:"column:target_id"`
}

// TransactionWithOptions 按调用方给的隔离级别开事务。
//
// 隔离级别是调用方的业务判断（比如「这批查询必须看到同一个时点」），model 只提供通道，
// 不替 service 决定该用哪一级。传 nil 等价于数据库默认级别。
func (m *SysRuleModel) TransactionWithOptions(
	ctx context.Context,
	opts sql.TxOptions,
	fn func(tx *gorm.DB) error,
) error {
	return m.db.WithContext(ctx).Transaction(fn, &opts)
}

// ListSnapshotRowsTx 读启用规则及分配（事务内）。
func (m *SysRuleModel) ListSnapshotRowsTx(ctx context.Context, tx *gorm.DB) ([]RuleSnapshotRow, error) {
	ruleTable := SysRuleEntity{}.TableName()
	assignmentTable := SysRuleAssignmentEntity{}.TableName()

	var rows []RuleSnapshotRow
	err := tx.WithContext(ctx).Model(&SysRuleEntity{}).
		Select(ruleTable+".id AS id, "+ruleTable+".domain AS domain, "+ruleTable+".config AS config, "+
			"a.target_type AS target_type, a.target_id AS target_id").
		Joins("LEFT JOIN "+assignmentTable+" AS a ON a.rule_id = "+ruleTable+".id").
		Where(ruleTable+".status = ?", RuleStatusEnabled).
		Scan(&rows).Error
	return rows, err
}
