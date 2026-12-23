package seomodel

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	seoenums "go_wp/internal/module/seo/enums"
	"go_wp/pkg/rls"
)

// Budget 是工程某币种的预算额度。
type Budget struct {
	ProjectID      string    `gorm:"column:project_id;primaryKey"`
	Currency       string    `gorm:"column:currency;primaryKey"`
	LimitAmount    string    `gorm:"column:limit_amount"`
	ReservedAmount string    `gorm:"column:reserved_amount"`
	SpentAmount    string    `gorm:"column:spent_amount"`
	CreateTime     time.Time `gorm:"column:create_time;autoCreateTime"`
	UpdateTime     time.Time `gorm:"column:update_time;autoUpdateTime"`
}

func (Budget) TableName() string { return "seo_budgets" }

// BudgetReservation 是一次额度预留。
type BudgetReservation struct {
	ID           string     `gorm:"column:id;primaryKey"`
	ProjectID    string     `gorm:"column:project_id"`
	Currency     string     `gorm:"column:currency"`
	Amount       string     `gorm:"column:amount"`
	ActualAmount *string    `gorm:"column:actual_amount"`
	Status       string     `gorm:"column:status"`
	SettledAt    *time.Time `gorm:"column:settled_at"`
	CreateTime   time.Time  `gorm:"column:create_time;autoCreateTime"`
	UpdateTime   time.Time  `gorm:"column:update_time;autoUpdateTime"`
}

func (BudgetReservation) TableName() string { return "seo_budget_reservations" }

// SaveBudget 创建或更新预算上限；已有预留/已花额度不被覆盖，且新上限不得低于已占用额度。
func (m *Model) SaveBudget(ctx context.Context, projectID, currency, limit string) error {
	return rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
		now := time.Now()
		res := tx.Exec(`
			INSERT INTO seo_budgets (project_id, currency, limit_amount, reserved_amount, spent_amount, create_time, update_time)
			VALUES (?, ?, ?::numeric, 0, 0, ?, ?)
			ON CONFLICT (project_id, currency) DO UPDATE SET
				limit_amount = EXCLUDED.limit_amount,
				update_time = EXCLUDED.update_time
			WHERE seo_budgets.reserved_amount + seo_budgets.spent_amount <= EXCLUDED.limit_amount`,
			projectID, currency, limit, now, now,
		)
		if res.Error != nil {
			return res.Error
		}
		if res.RowsAffected == 0 {
			return seoenums.Err(seoenums.ErrBudgetAmount)
		}
		return nil
	})
}

// ListBudgets 读取工程全部币种预算。
func (m *Model) ListBudgets(ctx context.Context, projectID string) ([]Budget, error) {
	var rows []Budget
	err := rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
		return tx.Where("project_id = ?", projectID).Order("currency ASC").Find(&rows).Error
	})
	return rows, err
}

// BudgetByCurrency 读取工程某币种预算。
func (m *Model) BudgetByCurrency(ctx context.Context, projectID, currency string) (*Budget, error) {
	var row Budget
	err := rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
		return tx.Where("project_id = ? AND currency = ?", projectID, currency).First(&row).Error
	})
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &row, nil
}

// ReserveBudget 原子预留额度，余额不足或未配置时失败。
func (m *Model) ReserveBudget(ctx context.Context, projectID, currency, amount string) (string, error) {
	reservationID := ""
	err := rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
		result := tx.Model(&Budget{}).
			Where("project_id = ? AND currency = ? AND limit_amount - spent_amount - reserved_amount >= ?::numeric",
				projectID, currency, amount).
			Updates(map[string]any{
				"reserved_amount": gorm.Expr("reserved_amount + ?::numeric", amount),
				"update_time":     time.Now(),
			})
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected == 0 {
			var count int64
			if err := tx.Model(&Budget{}).
				Where("project_id = ? AND currency = ?", projectID, currency).Count(&count).Error; err != nil {
				return err
			}
			if count == 0 {
				return seoenums.Err(seoenums.ErrBudgetMissing)
			}
			return seoenums.Err(seoenums.ErrBudgetExceeded)
		}
		reservation := &BudgetReservation{
			ID: uuid.NewString(), ProjectID: projectID, Currency: currency,
			Amount: amount, Status: "reserved",
		}
		if err := tx.Create(reservation).Error; err != nil {
			return err
		}
		reservationID = reservation.ID
		return nil
	})
	return reservationID, err
}

// SettleBudget 结算预留：释放预留额度，实际费用不超过预留。
func (m *Model) SettleBudget(ctx context.Context, projectID, reservationID, actual string) error {
	return rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
		var reservation BudgetReservation
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
			Where("project_id = ? AND id = ?", projectID, reservationID).First(&reservation).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return seoenums.Err(seoenums.ErrReservationGone)
			}
			return err
		}
		if reservation.Status != "reserved" {
			return seoenums.Err(seoenums.ErrReservationGone)
		}
		now := time.Now()
		result := tx.Model(&BudgetReservation{}).
			Where("project_id = ? AND id = ? AND status = ? AND amount >= ?::numeric",
				projectID, reservationID, "reserved", actual).
			Updates(map[string]any{
				"status": "settled", "actual_amount": actual,
				"settled_at": now, "update_time": now,
			})
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected == 0 {
			return seoenums.Err(seoenums.ErrBudgetAmount)
		}
		if err := tx.Model(&Budget{}).
			Where("project_id = ? AND currency = ?", projectID, reservation.Currency).
			Updates(map[string]any{
				"reserved_amount": gorm.Expr("reserved_amount - ?::numeric", reservation.Amount),
				"spent_amount":    gorm.Expr("spent_amount + ?::numeric", actual),
				"update_time":     now,
			}).Error; err != nil {
			return err
		}
		return nil
	})
}

// BudgetReservationByID 读取一次预留，供调用方展示与核对。
func (m *Model) BudgetReservationByID(ctx context.Context, projectID, reservationID string) (*BudgetReservation, error) {
	var row BudgetReservation
	err := rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
		return tx.Where("project_id = ? AND id = ?", projectID, reservationID).First(&row).Error
	})
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &row, nil
}
