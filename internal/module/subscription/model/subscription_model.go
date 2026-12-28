package subscriptionmodel

import (
	"context"
	"errors"
	"go_wp/pkg/database"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
	"time"
)

type Plan struct {
	ID, ProjectID, SiteID, Name, VariantID, IntervalUnit string
	IntervalCount, Version                               int
	Enabled                                              bool
	CreateTime, UpdateTime                               time.Time
}

func (Plan) TableName() string { return "subscription_plans" }

type Contract struct {
	ID, ProjectID, SiteID, PlanID       string
	SourceOrderID, SourceItemID, UserID uint64
	Name, State                         string
	Version, IntervalCount, AnchorDay   int
	IntervalUnit, Currency              string
	MaximumTotal                        int64
	OrderRequest                        string
	ConsentedAt, NextAt                 time.Time
	PeriodNumber                        int
	OpenOrderID                         *uint64
	FailureCode                         string
	Attempts                            int
	CreateTime, UpdateTime              time.Time
}

func (Contract) TableName() string { return "subscription_contracts" }

type Period struct {
	PaymentInstructions       string
	ID, ProjectID, ContractID string
	PeriodNumber              int
	DueAt                     time.Time
	OrderID                   uint64
	OrderNo                   string
	Total                     int64
	Currency, State           string
	CreateTime, UpdateTime    time.Time
}

func (Period) TableName() string { return "subscription_periods" }

type Model struct{ db *gorm.DB }

func NewModel(db *gorm.DB) *Model { return &Model{db: db} }
func (m *Model) Plans(ctx context.Context, project, site string) ([]Plan, error) {
	rows := []Plan{}
	q := database.DB(ctx, m.db).Where("project_id = ?", project)
	if site != "" {
		q = q.Where("site_id = ?", site)
	}
	err := q.Order("create_time DESC,id").Limit(200).Find(&rows).Error
	return rows, err
}
func (m *Model) Plan(ctx context.Context, project, site, id string) (*Plan, error) {
	var row Plan
	err := database.DB(ctx, m.db).Where("project_id = ? AND site_id = ? AND id = ?", project, site, id).First(&row).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &row, nil
}
func (m *Model) PlanTx(tx *gorm.DB, project, id string) (*Plan, error) {
	var row Plan
	err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("project_id = ? AND id = ?", project, id).First(&row).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	return &row, err
}
func (m *Model) CreatePlanTx(tx *gorm.DB, row *Plan) error { return tx.Create(row).Error }
func (m *Model) ReplacePlanTx(tx *gorm.DB, row *Plan) error {
	return tx.Model(&Plan{}).Where("project_id = ? AND id = ?", row.ProjectID, row.ID).Select("name", "variant_id", "interval_unit", "interval_count", "enabled", "version", "update_time").Updates(row).Error
}
func (m *Model) ContractTx(tx *gorm.DB, project, id string) (*Contract, error) {
	var row Contract
	err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("project_id = ? AND id = ?", project, id).First(&row).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	return &row, err
}
func (m *Model) EnrollmentTx(tx *gorm.DB, project, plan string, user, item uint64) (*Contract, error) {
	var row Contract
	err := tx.Where("project_id = ? AND plan_id = ? AND user_id = ? AND source_item_id = ?", project, plan, user, item).First(&row).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	return &row, err
}
func (m *Model) CreateContractTx(tx *gorm.DB, row *Contract) error { return tx.Create(row).Error }
func (m *Model) ReplaceContractTx(tx *gorm.DB, row *Contract) error {
	return tx.Model(&Contract{}).Where("project_id = ? AND id = ?", row.ProjectID, row.ID).Select("state", "version", "next_at", "period_number", "open_order_id", "failure_code", "attempts", "update_time").Updates(row).Error
}
func (m *Model) CreatePeriodTx(tx *gorm.DB, row *Period) error { return tx.Create(row).Error }
func (m *Model) SetPeriodStateTx(tx *gorm.DB, project string, order uint64, state string, now time.Time) error {
	return tx.Model(&Period{}).Where("project_id = ? AND order_id = ?", project, order).Updates(map[string]any{"state": state, "update_time": now}).Error
}
func (m *Model) Contracts(ctx context.Context, project, site string, user uint64) ([]Contract, error) {
	rows := []Contract{}
	q := database.DB(ctx, m.db).Where("project_id = ?", project)
	if site != "" {
		q = q.Where("site_id = ?", site)
	}
	if user > 0 {
		q = q.Where("user_id = ?", user)
	}
	err := q.Order("create_time DESC,id").Limit(200).Find(&rows).Error
	return rows, err
}
func (m *Model) Periods(ctx context.Context, project, id string) ([]Period, error) {
	rows := []Period{}
	err := database.DB(ctx, m.db).Where("project_id = ? AND contract_id = ?", project, id).Order("period_number DESC").Limit(100).Find(&rows).Error
	return rows, err
}
func (m *Model) Due(ctx context.Context, project string, sites []string, now time.Time) ([]string, error) {
	rows := []string{}
	err := database.DB(ctx, m.db).Model(&Contract{}).Where("project_id = ? AND site_id IN ? AND state = 'active' AND (next_at <= ? OR open_order_id IS NOT NULL)", project, sites, now).Order("update_time,id").Limit(50).Pluck("id", &rows).Error
	return rows, err
}
