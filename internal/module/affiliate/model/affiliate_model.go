package affiliatemodel

import (
	"context"
	"errors"
	"go_wp/pkg/rls"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
	"time"
)

type Program struct {
	SiteID, ProjectID            string
	Enabled                      bool
	EnabledAt                    *time.Time
	RateBP, HoldDays, WindowDays int
	CreateTime, UpdateTime       time.Time
}

func (Program) TableName() string { return "affiliate_programs" }

type Member struct {
	ID, ProjectID, SiteID  string
	UserID                 uint64
	Code, Status           string
	ApprovedAt             *time.Time
	CreateTime, UpdateTime time.Time
}

func (Member) TableName() string { return "affiliate_members" }

type Visitor struct {
	ProjectID, SiteID, ActorHash string
	AttributionID                *string
	CreateTime, UpdateTime       time.Time
}

func (Visitor) TableName() string { return "affiliate_visitors" }

type Attribution struct {
	ID, ProjectID, SiteID, AffiliateID, ActorHash string
	ExpiresAt, CreateTime, UpdateTime             time.Time
}

func (Attribution) TableName() string { return "affiliate_attributions" }

type Commission struct {
	ID, ProjectID, SiteID, AffiliateID           string
	OrderID                                      uint64
	OrderNo, Currency                            string
	OriginalTotal, Basis, Gross, Amount, Settled int64
	RateBP                                       int
	FactRevision                                 int64
	MatureAt, CreateTime, UpdateTime             time.Time
}

func (Commission) TableName() string { return "affiliate_commissions" }

type Settlement struct {
	ID, ProjectID, SiteID, AffiliateID, Currency string
	Amount                                       int64
	Reference                                    string
	OperatorID                                   uint64
	CreateTime, UpdateTime                       time.Time
}

func (Settlement) TableName() string { return "affiliate_settlements" }

type SettlementItem struct {
	ID, ProjectID, SiteID, SettlementID, CommissionID string
	Amount                                            int64
	CreateTime, UpdateTime                            time.Time
}

func (SettlementItem) TableName() string { return "affiliate_settlement_items" }

type Model struct{ db *gorm.DB }

func NewModel(db *gorm.DB) *Model { return &Model{db: db} }
func (m *Model) Transaction(ctx context.Context, project string, fn func(*gorm.DB) error) error {
	return rls.InProjectScope(ctx, m.db, project, fn)
}
func (m *Model) ProgramTx(ctx context.Context, tx *gorm.DB, project, site string, lock bool) (*Program, error) {
	var row Program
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
func (m *Model) SaveProgramTx(ctx context.Context, tx *gorm.DB, row *Program) error {
	return tx.WithContext(ctx).Clauses(clause.OnConflict{Columns: []clause.Column{{Name: "site_id"}}, UpdateAll: true}).Create(row).Error
}
func (m *Model) MemberTx(ctx context.Context, tx *gorm.DB, project, site, id, code string, user uint64, lock bool) (*Member, error) {
	var row Member
	q := tx.WithContext(ctx).Where("project_id=? AND site_id=?", project, site)
	if id != "" {
		q = q.Where("id=?", id)
	} else if code != "" {
		q = q.Where("code=?", code)
	} else {
		q = q.Where("user_id=?", user)
	}
	if lock {
		q = q.Clauses(clause.Locking{Strength: "UPDATE"})
	}
	err := q.First(&row).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	return &row, err
}
func (m *Model) CreateMemberTx(ctx context.Context, tx *gorm.DB, row *Member) error {
	return tx.WithContext(ctx).Create(row).Error
}
func (m *Model) UpdateMemberTx(ctx context.Context, tx *gorm.DB, row *Member) error {
	return tx.WithContext(ctx).Model(&Member{}).Where("project_id=? AND site_id=? AND id=?", row.ProjectID, row.SiteID, row.ID).Select("status", "approved_at", "update_time").Updates(row).Error
}
func (m *Model) LockVisitorTx(ctx context.Context, tx *gorm.DB, project, site, actor string) (*Visitor, error) {
	row := Visitor{ProjectID: project, SiteID: site, ActorHash: actor, CreateTime: time.Now().UTC(), UpdateTime: time.Now().UTC()}
	if err := tx.WithContext(ctx).Clauses(clause.OnConflict{DoNothing: true}).Create(&row).Error; err != nil {
		return nil, err
	}
	var found Visitor
	err := tx.WithContext(ctx).Clauses(clause.Locking{Strength: "UPDATE"}).Where("project_id=? AND site_id=? AND actor_hash=?", project, site, actor).First(&found).Error
	return &found, err
}
func (m *Model) UpdateVisitorTx(ctx context.Context, tx *gorm.DB, row *Visitor) error {
	return tx.WithContext(ctx).Model(&Visitor{}).Where("project_id=? AND site_id=? AND actor_hash=?", row.ProjectID, row.SiteID, row.ActorHash).Select("attribution_id", "update_time").Updates(row).Error
}
func (m *Model) AttributionTx(ctx context.Context, tx *gorm.DB, project, site, id string) (*Attribution, error) {
	var row Attribution
	err := tx.WithContext(ctx).Where("project_id=? AND site_id=? AND id=?", project, site, id).First(&row).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	return &row, err
}
func (m *Model) CreateAttributionTx(ctx context.Context, tx *gorm.DB, row *Attribution) error {
	return tx.WithContext(ctx).Create(row).Error
}
func (m *Model) CommissionTx(ctx context.Context, tx *gorm.DB, project, site string, order uint64) (*Commission, error) {
	var row Commission
	err := tx.WithContext(ctx).Clauses(clause.Locking{Strength: "UPDATE"}).Where("project_id=? AND site_id=? AND order_id=?", project, site, order).First(&row).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	return &row, err
}
func (m *Model) CreateCommissionTx(ctx context.Context, tx *gorm.DB, row *Commission) error {
	return tx.WithContext(ctx).Create(row).Error
}
func (m *Model) ReplaceCommissionTx(ctx context.Context, tx *gorm.DB, row *Commission) error {
	return tx.WithContext(ctx).Model(&Commission{}).Where("project_id=? AND site_id=? AND id=?", row.ProjectID, row.SiteID, row.ID).Select("amount", "settled", "fact_revision", "update_time").Updates(row).Error
}
func (m *Model) SettlementTx(ctx context.Context, tx *gorm.DB, project, id string) (*Settlement, error) {
	var row Settlement
	err := tx.WithContext(ctx).Where("project_id=? AND id=?", project, id).First(&row).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	return &row, err
}
func (m *Model) LockPayableTx(ctx context.Context, tx *gorm.DB, project, site, member, currency string, now time.Time) ([]Commission, error) {
	var rows []Commission
	err := tx.WithContext(ctx).Clauses(clause.Locking{Strength: "UPDATE"}).Where("project_id=? AND site_id=? AND affiliate_id=? AND currency=? AND mature_at<=? AND amount<>settled", project, site, member, currency, now).Order("id").Find(&rows).Error
	return rows, err
}
func (m *Model) CreateSettlementTx(ctx context.Context, tx *gorm.DB, row *Settlement, items []SettlementItem) error {
	if err := tx.WithContext(ctx).Create(row).Error; err != nil {
		return err
	}
	return tx.WithContext(ctx).Create(&items).Error
}
func (m *Model) ReadTx(ctx context.Context, tx *gorm.DB, project, site string, user uint64) ([]Member, []Commission, []Settlement, error) {
	var members []Member
	var commissions []Commission
	var settlements []Settlement
	q := tx.WithContext(ctx).Where("project_id=? AND site_id=?", project, site)
	if user > 0 {
		q = q.Where("user_id=?", user)
	}
	if err := q.Session(&gorm.Session{}).Model(&Member{}).Order("create_time DESC").Limit(100).Find(&members).Error; err != nil {
		return nil, nil, nil, err
	}
	ids := make([]string, len(members))
	for i := range members {
		ids[i] = members[i].ID
	}
	if len(ids) == 0 {
		return members, commissions, settlements, nil
	}
	base := tx.WithContext(ctx).Where("project_id=? AND site_id=? AND affiliate_id IN ?", project, site, ids)
	if err := base.Session(&gorm.Session{}).Model(&Commission{}).Order("order_id DESC").Limit(200).Find(&commissions).Error; err != nil {
		return nil, nil, nil, err
	}
	err := base.Session(&gorm.Session{}).Model(&Settlement{}).Order("create_time DESC").Limit(100).Find(&settlements).Error
	return members, commissions, settlements, err
}

type CommissionEvent struct {
	ID, ProjectID, SiteID, CommissionID string
	OrderID                             uint64
	Revision, AmountBefore, AmountAfter int64
	Reason                              string
	CreateTime, UpdateTime              time.Time
}

func (CommissionEvent) TableName() string { return "affiliate_commission_events" }
func (m *Model) CreateEventTx(ctx context.Context, tx *gorm.DB, row *CommissionEvent) error {
	return tx.WithContext(ctx).Create(row).Error
}
func (m *Model) EventsTx(ctx context.Context, tx *gorm.DB, project, site string, commissions []string) ([]CommissionEvent, error) {
	var rows []CommissionEvent
	err := tx.WithContext(ctx).Where("project_id=? AND site_id=? AND commission_id IN ?", project, site, commissions).Order("create_time DESC,id DESC").Limit(200).Find(&rows).Error
	return rows, err
}

type Balance struct {
	AffiliateID, Currency string
	Payable, Pending      int64
}

func (m *Model) BalancesTx(ctx context.Context, tx *gorm.DB, project, site string, user uint64, now time.Time) ([]Balance, error) {
	var rows []Balance
	q := tx.WithContext(ctx).Model(&Commission{}).Where("project_id=? AND site_id=?", project, site)
	if user > 0 {
		q = q.Where("affiliate_id IN (?)", tx.Model(&Member{}).Select("id").Where("project_id=? AND site_id=? AND user_id=?", project, site, user))
	}
	err := q.Select("affiliate_id,currency,COALESCE(SUM(CASE WHEN mature_at<=? THEN amount-settled ELSE 0 END),0) AS payable,COALESCE(SUM(CASE WHEN mature_at>? THEN amount ELSE 0 END),0) AS pending", now, now).Group("affiliate_id,currency").Order("affiliate_id,currency").Scan(&rows).Error
	return rows, err
}

func (m *Model) LockCommissionOrdersTx(ctx context.Context, tx *gorm.DB, project, site, member, currency string, now time.Time) ([]uint64, error) {
	var rows []Commission
	err := tx.WithContext(ctx).Clauses(clause.Locking{Strength: "UPDATE"}).Where("project_id=? AND site_id=? AND affiliate_id=? AND currency=? AND mature_at<=?", project, site, member, currency, now).Order("id").Find(&rows).Error
	ids := make([]uint64, len(rows))
	for i := range rows {
		ids[i] = rows[i].OrderID
	}
	return ids, err
}
