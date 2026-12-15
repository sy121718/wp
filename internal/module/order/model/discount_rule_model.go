package model

import (
	"context"
	"strings"
	"time"

	"gorm.io/gorm"

	json "go_wp/pkg/jsonx"
	"go_wp/pkg/rls"
)

// DiscountRuleEntity 是 discount_rules 的一行：一条折扣规则（条件组 AND + 动作）。
type DiscountRuleEntity struct {
	ID          string     `gorm:"column:id;primaryKey"`
	ProjectID   string     `gorm:"column:project_id"`
	Name        string     `gorm:"column:name"`
	Status      int        `gorm:"column:status"`
	Priority    int        `gorm:"column:priority"`
	Stackable   bool       `gorm:"column:stackable"`
	StopFurther bool       `gorm:"column:stop_further"`
	StartsAt    *time.Time `gorm:"column:starts_at"`
	EndsAt      *time.Time `gorm:"column:ends_at"`
	CreateTime  time.Time  `gorm:"column:create_time"`
	UpdateTime  time.Time  `gorm:"column:update_time"`

	Conditions []*DiscountConditionEntity `gorm:"-"`
	Actions    []*DiscountActionEntity    `gorm:"-"`
}

func (DiscountRuleEntity) TableName() string { return "discount_rules" }

// DiscountConditionEntity 是一条规则条件。
type DiscountConditionEntity struct {
	ID        string    `gorm:"column:id;primaryKey"`
	ProjectID string    `gorm:"column:project_id"`
	RuleID    string    `gorm:"column:rule_id"`
	Kind      string    `gorm:"column:kind"`
	Values    json.RawMessage `gorm:"column:values"`
	CreateTime time.Time `gorm:"column:create_time"`
}

func (DiscountConditionEntity) TableName() string { return "discount_rule_conditions" }

// DiscountActionEntity 是一条规则动作。
type DiscountActionEntity struct {
	ID         string          `gorm:"column:id;primaryKey"`
	ProjectID  string          `gorm:"column:project_id"`
	RuleID     string          `gorm:"column:rule_id"`
	Kind       string          `gorm:"column:kind"`
	Value      int64           `gorm:"column:value"`
	Params     json.RawMessage `gorm:"column:params"`
	CreateTime time.Time       `gorm:"column:create_time"`
}

func (DiscountActionEntity) TableName() string { return "discount_rule_actions" }

// ListDiscountRules 按 priority 升序取工程全部折扣规则（含条件与动作）。
func (m *OrderModel) ListDiscountRules(ctx context.Context, projectID string) ([]*DiscountRuleEntity, error) {
	var rules []*DiscountRuleEntity
	err := rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
		if err := tx.WithContext(ctx).Where("project_id = ?", projectID).
			Order("priority ASC, create_time ASC").Find(&rules).Error; err != nil {
			return err
		}
		if len(rules) == 0 {
			return nil
		}
		ids := make([]string, 0, len(rules))
		for _, r := range rules {
			ids = append(ids, r.ID)
		}
		var conds []*DiscountConditionEntity
		if err := tx.WithContext(ctx).Where("rule_id IN ?", ids).Order("create_time ASC").Find(&conds).Error; err != nil {
			return err
		}
		var acts []*DiscountActionEntity
		if err := tx.WithContext(ctx).Where("rule_id IN ?", ids).Order("create_time ASC").Find(&acts).Error; err != nil {
			return err
		}
		byRule := map[string]*DiscountRuleEntity{}
		for _, r := range rules {
			byRule[r.ID] = r
		}
		for _, c := range conds {
			if r := byRule[c.RuleID]; r != nil {
				r.Conditions = append(r.Conditions, c)
			}
		}
		for _, a := range acts {
			if r := byRule[a.RuleID]; r != nil {
				r.Actions = append(r.Actions, a)
			}
		}
		return nil
	})
	return rules, err
}

// CreateDiscountRuleTx 插入规则及其条件/动作（同事务）。
func (m *OrderModel) CreateDiscountRuleTx(ctx context.Context, tx *gorm.DB, e *DiscountRuleEntity) error {
	if err := rls.ScopeTx(tx, e.ProjectID); err != nil {
		return err
	}
	if err := tx.WithContext(ctx).Create(e).Error; err != nil {
		return err
	}
	return insertDiscountChildrenTx(ctx, tx, e)
}

// UpdateDiscountRuleTx 更新规则字段并整体替换其条件/动作（同事务）。
func (m *OrderModel) UpdateDiscountRuleTx(ctx context.Context, tx *gorm.DB, e *DiscountRuleEntity) error {
	if err := rls.ScopeTx(tx, e.ProjectID); err != nil {
		return err
	}
	if err := tx.WithContext(ctx).Model(&DiscountRuleEntity{}).
		Where("id = ? AND project_id = ?", e.ID, e.ProjectID).
		Updates(map[string]any{
			"name": e.Name, "status": e.Status, "priority": e.Priority,
			"stackable": e.Stackable, "stop_further": e.StopFurther,
			"starts_at": e.StartsAt, "ends_at": e.EndsAt, "update_time": e.UpdateTime,
		}).Error; err != nil {
		return err
	}
	if err := tx.WithContext(ctx).Where("rule_id = ?", e.ID).Delete(&DiscountConditionEntity{}).Error; err != nil {
		return err
	}
	if err := tx.WithContext(ctx).Where("rule_id = ?", e.ID).Delete(&DiscountActionEntity{}).Error; err != nil {
		return err
	}
	return insertDiscountChildrenTx(ctx, tx, e)
}

func insertDiscountChildrenTx(ctx context.Context, tx *gorm.DB, e *DiscountRuleEntity) error {
	if len(e.Conditions) > 0 {
		if err := tx.WithContext(ctx).Create(&e.Conditions).Error; err != nil {
			return err
		}
	}
	if len(e.Actions) > 0 {
		if err := tx.WithContext(ctx).Create(&e.Actions).Error; err != nil {
			return err
		}
	}
	return nil
}

// DeleteDiscountRuleTx 删除规则（条件/动作随外键级联）。
func (m *OrderModel) DeleteDiscountRuleTx(ctx context.Context, tx *gorm.DB, projectID, id string) error {
	if err := rls.ScopeTx(tx, projectID); err != nil {
		return err
	}
	return tx.WithContext(ctx).Where("id = ? AND project_id = ?", id, projectID).Delete(&DiscountRuleEntity{}).Error
}

// CustomerOrderStats 统计客户历史已付款及之后状态的订单数与累计消费（折扣规则「首单 / 消费额」条件用）。
func (m *OrderModel) CustomerOrderStats(ctx context.Context, projectID string, userID *uint64, email string) (count int, spent int64, err error) {
	email = strings.TrimSpace(email)
	err = rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
		q := tx.WithContext(ctx).Table("orders").Where("project_id = ?", projectID).
			Where("status IN ?", []string{"paid", "shipped", "completed"})
		switch {
		case userID != nil:
			q = q.Where("user_id = ?", *userID)
		case email != "":
			q = q.Where("LOWER(customer_email) = LOWER(?)", email)
		default:
			return nil
		}
		return q.Select("COUNT(*) AS cnt, COALESCE(SUM(total),0) AS spent").
			Row().Scan(&count, &spent)
	})
	return count, spent, err
}

// OrderDiscountDetailEntity 是订单上一条折扣规则命中明细。
type OrderDiscountDetailEntity struct {
	ID         string    `gorm:"column:id;primaryKey"`
	ProjectID  string    `gorm:"column:project_id"`
	OrderID    uint64    `gorm:"column:order_id"`
	RuleID     string    `gorm:"column:rule_id"`
	RuleName   string    `gorm:"column:rule_name"`
	Kind       string    `gorm:"column:kind"`
	Amount     int64     `gorm:"column:amount"`
	CreateTime time.Time `gorm:"column:create_time"`
}

func (OrderDiscountDetailEntity) TableName() string { return "order_discount_details" }

// CreateDiscountDetailsTx 批量写入订单折扣明细。
func (m *OrderModel) CreateDiscountDetailsTx(ctx context.Context, tx *gorm.DB, rows []*OrderDiscountDetailEntity) error {
	if len(rows) == 0 {
		return nil
	}
	if err := rls.ScopeTx(tx, rows[0].ProjectID); err != nil {
		return err
	}
	return tx.WithContext(ctx).Create(&rows).Error
}

// ListDiscountDetails 读订单的折扣规则命中明细。
func (m *OrderModel) ListDiscountDetails(ctx context.Context, projectID string, orderID uint64) ([]*OrderDiscountDetailEntity, error) {
	var rows []*OrderDiscountDetailEntity
	err := rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
		return tx.WithContext(ctx).Where("project_id = ? AND order_id = ?", projectID, orderID).
			Order("create_time ASC").Find(&rows).Error
	})
	return rows, err
}
