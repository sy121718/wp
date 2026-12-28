package loyaltymodel

import (
	"context"
	"errors"
	"github.com/google/uuid"
	"go_wp/pkg/rls"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
	"time"
)

type Policy struct {
	SiteID, ProjectID                   string
	Enabled                             bool
	EnabledAt                           *time.Time
	Currency                            string
	EarnPer100                          int64 `gorm:"column:earn_per_100"`
	MaxOrderPoints, MaxBalance          int64
	ExpiryDays                          int
	RedeemMin, RedeemMax, CentsPerPoint int64
	CouponDays                          int
	CreateTime, UpdateTime              time.Time
}

func (Policy) TableName() string { return "loyalty_policies" }

type Account struct {
	ID, ProjectID, SiteID  string
	UserID                 uint64
	Balance                int64
	CreateTime, UpdateTime time.Time
}

func (Account) TableName() string { return "loyalty_accounts" }

type Lot struct {
	ID, ProjectID, SiteID                                                                     string
	UserID, OrderID                                                                           uint64
	Currency                                                                                  string
	OriginalBasis, OriginalTotal, Granted, DebtOffset, Reversed, Spent, Expired, FactRevision int64
	ExpiresAt, CreateTime, UpdateTime                                                         time.Time
}

func (Lot) TableName() string { return "loyalty_lots" }

type Entry struct {
	ID                     uint64
	ProjectID, SiteID      string
	UserID                 uint64
	Kind, SourceID         string
	Delta, BalanceAfter    int64
	CreateTime, UpdateTime time.Time
}

func (Entry) TableName() string { return "loyalty_ledger" }

type Redemption struct {
	ID, ProjectID, SiteID             string
	UserID                            uint64
	Points, Amount                    int64
	CouponID                          uint64
	CouponCode                        string
	ExpiresAt, CreateTime, UpdateTime time.Time
}

func (Redemption) TableName() string { return "loyalty_redemptions" }

type Model struct{ db *gorm.DB }

func NewModel(db *gorm.DB) *Model { return &Model{db: db} }
func (m *Model) Transaction(ctx context.Context, project string, fn func(*gorm.DB) error) error {
	return rls.InProjectScope(ctx, m.db, project, fn)
}
func (m *Model) PolicyTx(ctx context.Context, tx *gorm.DB, project, site string, lock bool) (*Policy, error) {
	var row Policy
	q := tx.WithContext(ctx).Where("project_id=? AND site_id=?", project, site)
	if lock {
		q = q.Clauses(clause.Locking{Strength: "UPDATE"})
	}
	err := q.First(&row).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	return &row, err
}
func (m *Model) SavePolicyTx(ctx context.Context, tx *gorm.DB, row *Policy) error {
	return tx.WithContext(ctx).Clauses(clause.OnConflict{Columns: []clause.Column{{Name: "site_id"}}, UpdateAll: true}).Create(row).Error
}
func (m *Model) LockAccountTx(ctx context.Context, tx *gorm.DB, project, site string, user uint64) (*Account, error) {
	now := time.Now().UTC()
	row := Account{ID: uuid.NewString(), ProjectID: project, SiteID: site, UserID: user, CreateTime: now, UpdateTime: now}
	if err := tx.WithContext(ctx).Clauses(clause.OnConflict{DoNothing: true}).Create(&row).Error; err != nil {
		return nil, err
	}
	row = Account{}
	err := tx.WithContext(ctx).Clauses(clause.Locking{Strength: "UPDATE"}).Where("project_id=? AND site_id=? AND user_id=?", project, site, user).First(&row).Error
	return &row, err
}
func (m *Model) ReplaceAccountTx(ctx context.Context, tx *gorm.DB, row *Account) error {
	return tx.WithContext(ctx).Model(&Account{}).Where("id=? AND project_id=? AND site_id=?", row.ID, row.ProjectID, row.SiteID).Select("balance", "update_time").Updates(row).Error
}
func (m *Model) LotsTx(ctx context.Context, tx *gorm.DB, project, site string, user uint64) ([]Lot, error) {
	var rows []Lot
	err := tx.WithContext(ctx).Clauses(clause.Locking{Strength: "UPDATE"}).Where("project_id=? AND site_id=? AND user_id=?", project, site, user).Order("expires_at,id").Find(&rows).Error
	return rows, err
}
func (m *Model) CreateLotTx(ctx context.Context, tx *gorm.DB, row *Lot) error {
	return tx.WithContext(ctx).Create(row).Error
}
func (m *Model) ReplaceLotTx(ctx context.Context, tx *gorm.DB, row *Lot) error {
	return tx.WithContext(ctx).Model(&Lot{}).Where("id=? AND project_id=? AND site_id=?", row.ID, row.ProjectID, row.SiteID).Select("reversed", "spent", "expired", "fact_revision", "update_time").Updates(row).Error
}
func (m *Model) CreateEntryTx(ctx context.Context, tx *gorm.DB, row *Entry) error {
	return tx.WithContext(ctx).Create(row).Error
}
func (m *Model) RedemptionTx(ctx context.Context, tx *gorm.DB, id string) (*Redemption, error) {
	var row Redemption
	err := tx.WithContext(ctx).Where("id=?", id).First(&row).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	return &row, err
}
func (m *Model) CreateRedemptionTx(ctx context.Context, tx *gorm.DB, row *Redemption) error {
	return tx.WithContext(ctx).Create(row).Error
}
func (m *Model) Read(ctx context.Context, project, site string, user uint64) (*Account, []Entry, []Redemption, error) {
	var a Account
	var ledger []Entry
	var redemptions []Redemption
	err := m.Transaction(ctx, project, func(tx *gorm.DB) error {
		q := tx.WithContext(ctx).Where("project_id=? AND site_id=?", project, site)
		if user > 0 {
			q = q.Where("user_id=?", user)
		}
		if user > 0 {
			if err := q.Session(&gorm.Session{}).Model(&Account{}).First(&a).Error; err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
				return err
			}
		}
		if err := q.Session(&gorm.Session{}).Model(&Entry{}).Order("id DESC").Limit(100).Find(&ledger).Error; err != nil {
			return err
		}
		return q.Session(&gorm.Session{}).Model(&Redemption{}).Order("create_time DESC").Limit(50).Find(&redemptions).Error
	})
	return &a, ledger, redemptions, err
}

type ExpiringAccount struct {
	SiteID string
	UserID uint64
}

func (m *Model) DueAccounts(ctx context.Context, project string, sites []string, now time.Time, limit int) ([]ExpiringAccount, error) {
	var rows []ExpiringAccount
	err := m.Transaction(ctx, project, func(tx *gorm.DB) error {
		return tx.WithContext(ctx).Model(&Lot{}).Select("site_id,user_id").Where("project_id=? AND site_id IN ? AND expires_at<=? AND granted-debt_offset-reversed-spent-expired>0", project, sites, now).Group("site_id,user_id").Order("site_id,user_id").Limit(limit).Scan(&rows).Error
	})
	return rows, err
}
