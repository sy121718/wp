package model

import (
	"context"
	"strings"
	"time"

	"go_wp/pkg/database"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	json "go_wp/pkg/jsonx"
	"go_wp/pkg/rls"
)

// DiscountRuleEntity 是 discount_rules 的一行：一条折扣规则（条件组 AND + 动作内嵌 JSONB）。
type DiscountRuleEntity struct {
	ID            string          `gorm:"column:id;primaryKey"`
	ProjectID     string          `gorm:"column:project_id"`
	Name          string          `gorm:"column:name"`
	Status        int             `gorm:"column:status"`
	Priority      int             `gorm:"column:priority"`
	Stackable     bool            `gorm:"column:stackable"`
	StopFurther   bool            `gorm:"column:stop_further"`
	StartsAt      *time.Time      `gorm:"column:starts_at"`
	EndsAt        *time.Time      `gorm:"column:ends_at"`
	ConditionsRaw json.RawMessage `gorm:"column:conditions;not null"`
	ActionsRaw    json.RawMessage `gorm:"column:actions;not null"`
	CreateTime    time.Time       `gorm:"column:create_time"`
	UpdateTime    time.Time       `gorm:"column:update_time"`

	Conditions []*DiscountConditionEntity `gorm:"-"`
	Actions    []*DiscountActionEntity    `gorm:"-"`
}

func (DiscountRuleEntity) TableName() string { return "discount_rules" }

// DiscountConditionEntity 是一条内嵌在 discount_rules.conditions 中的规则条件。
type DiscountConditionEntity struct {
	Kind   string          `json:"kind"`
	Values json.RawMessage `json:"values"`
}

// DiscountActionEntity 是一条内嵌在 discount_rules.actions 中的规则动作。
type DiscountActionEntity struct {
	Kind   string          `json:"kind"`
	Value  int64           `json:"value"`
	Params json.RawMessage `json:"params,omitempty"`
}

// EncodeItems 将内存里的 Conditions / Actions 切片编码进 ConditionsRaw / ActionsRaw。
func (e *DiscountRuleEntity) EncodeItems() error {
	if e == nil {
		return nil
	}
	conds := e.Conditions
	if conds == nil {
		conds = []*DiscountConditionEntity{}
	}
	rawC, err := json.Marshal(conds)
	if err != nil {
		return err
	}
	acts := e.Actions
	if acts == nil {
		acts = []*DiscountActionEntity{}
	}
	rawA, err := json.Marshal(acts)
	if err != nil {
		return err
	}
	e.ConditionsRaw, e.ActionsRaw = rawC, rawA
	return nil
}

// DecodeItems 将 ConditionsRaw / ActionsRaw 解码进内存里的 Conditions / Actions 切片。
func (e *DiscountRuleEntity) DecodeItems() error {
	if e == nil {
		return nil
	}
	if len(e.ConditionsRaw) > 0 {
		if err := json.Unmarshal(e.ConditionsRaw, &e.Conditions); err != nil {
			return err
		}
	}
	if len(e.ActionsRaw) > 0 {
		if err := json.Unmarshal(e.ActionsRaw, &e.Actions); err != nil {
			return err
		}
	}
	return nil
}

// ListDiscountRules 按 priority 升序取工程全部折扣规则（单表直接解出条件与动作）。
func (m *OrderModel) ListDiscountRules(ctx context.Context, projectID string) ([]*DiscountRuleEntity, error) {
	var rules []*DiscountRuleEntity
	err := rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
		query := tx.WithContext(ctx).Where("project_id = ?", projectID).Order("priority ASC, create_time ASC")
		if database.InTx(ctx) {
			query = query.Clauses(clause.Locking{Strength: "SHARE"})
		}
		if err := query.Find(&rules).Error; err != nil {
			return err
		}
		for _, r := range rules {
			if err := r.DecodeItems(); err != nil {
				return err
			}
		}
		return nil
	})
	return rules, err
}

// CreateDiscountRuleTx 插入规则及其条件/动作。
func (m *OrderModel) CreateDiscountRuleTx(ctx context.Context, tx *gorm.DB, e *DiscountRuleEntity) error {
	if err := rls.ScopeTx(tx, e.ProjectID); err != nil {
		return err
	}
	if err := e.EncodeItems(); err != nil {
		return err
	}
	return tx.WithContext(ctx).Create(e).Error
}

// UpdateDiscountRuleTx 更新规则字段及条件/动作。
func (m *OrderModel) UpdateDiscountRuleTx(ctx context.Context, tx *gorm.DB, e *DiscountRuleEntity) error {
	if err := rls.ScopeTx(tx, e.ProjectID); err != nil {
		return err
	}
	if err := e.EncodeItems(); err != nil {
		return err
	}
	return tx.WithContext(ctx).Model(&DiscountRuleEntity{}).
		Where("id = ? AND project_id = ?", e.ID, e.ProjectID).
		Updates(map[string]any{
			"name": e.Name, "status": e.Status, "priority": e.Priority,
			"stackable": e.Stackable, "stop_further": e.StopFurther,
			"starts_at": e.StartsAt, "ends_at": e.EndsAt,
			"conditions": e.ConditionsRaw, "actions": e.ActionsRaw,
			"update_time": e.UpdateTime,
		}).Error
}

// DeleteDiscountRuleTx 删除规则。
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
			Where("status IN ?", []string{"paid", "ready_to_ship", "partial_shipped", "shipped", "reshipping", "completed"})
		switch {
		case userID != nil:
			q = q.Where("user_id = ?", *userID)
		case email != "":
			q = q.Where("LOWER(customer_email) = LOWER(?)", email)
		default:
			return nil
		}
		return q.Select("COUNT(*) AS cnt, COALESCE(SUM(COALESCE(NULLIF(base_total, 0), total)),0) AS spent").
			Row().Scan(&count, &spent)
	})
	return count, spent, err
}

// OrderDiscountDetailEntity 是订单上的一条折扣规则命中明细（存于 orders.discount_details JSONB）。
type OrderDiscountDetailEntity struct {
	RuleID   string `json:"ruleId"`
	RuleName string `json:"ruleName"`
	Kind     string `json:"kind"`
	Amount   int64  `json:"amount"`
}

// ListDiscountDetails 读订单的折扣规则命中明细。
func (m *OrderModel) ListDiscountDetails(ctx context.Context, projectID string, orderID uint64) ([]*OrderDiscountDetailEntity, error) {
	var raw json.RawMessage
	err := rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
		return tx.WithContext(ctx).Table("orders").
			Select("discount_details").
			Where("project_id = ? AND id = ?", projectID, orderID).
			Row().Scan(&raw)
	})
	if err != nil {
		return nil, err
	}
	if len(raw) == 0 {
		return []*OrderDiscountDetailEntity{}, nil
	}
	var rows []*OrderDiscountDetailEntity
	if err := json.Unmarshal(raw, &rows); err != nil {
		return []*OrderDiscountDetailEntity{}, nil
	}
	return rows, nil
}

// RenameDiscountDraftTx 只修改仍停用且原名一致的记录。预演时只核对相同条件。
func (m *OrderModel) RenameDiscountDraftTx(ctx context.Context, tx *gorm.DB, project, id, before, after string, dryRun bool) (bool, error) {
	if err := rls.ScopeTx(tx, project); err != nil {
		return false, err
	}
	q := tx.WithContext(ctx).Model(&DiscountRuleEntity{}).Where("project_id = ? AND id = ? AND status = 0 AND name = ?", project, id, before)
	if dryRun {
		var count int64
		err := q.Count(&count).Error
		return count == 1, err
	}
	res := q.Updates(map[string]any{"name": after, "update_time": time.Now().UTC()})
	return res.RowsAffected == 1, res.Error
}
