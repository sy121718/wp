package giftcardmodel

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"go_wp/pkg/database"
	"go_wp/pkg/pagination"
	"go_wp/pkg/rls"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type Card struct {
	ID                                string `gorm:"primaryKey"`
	ProjectID, SiteID                 string
	UserID                            uint64
	Name, Currency                    string
	Balance, Funded                   int64
	Frozen                            bool
	ExpiresAt, CreateTime, UpdateTime time.Time
}

func (Card) TableName() string { return "gift_cards" }

type Entry struct {
	ID                              string `gorm:"primaryKey"`
	ProjectID, SiteID, CardID, Kind string
	Delta, BalanceAfter             int64
	Days                            int
	OrderID                         *uint64
	OrderNo                         string
	OperatorID                      uint64
	Reason                          string
	CreateTime                      time.Time
}

func (Entry) TableName() string { return "gift_card_entries" }

type Model struct{ db *gorm.DB }

func NewModel(db *gorm.DB) *Model { return &Model{db: db} }
func (m *Model) Transaction(ctx context.Context, project string, fn func(*gorm.DB) error) error {
	return rls.InProjectScope(ctx, m.db, project, fn)
}
func (m *Model) CreateTx(tx *gorm.DB, c *Card) (bool, error) {
	r := tx.Clauses(clause.OnConflict{Columns: []clause.Column{{Name: "id"}}, DoNothing: true}).Create(c)
	return r.RowsAffected == 1, r.Error
}
func (m *Model) LockTx(tx *gorm.DB, project, site, id string) (*Card, error) {
	var c Card
	e := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("project_id=? AND site_id=? AND id=?", project, site, id).Take(&c).Error
	if errors.Is(e, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	return &c, e
}
func (m *Model) EntryTx(tx *gorm.DB, project, site, id string) (*Entry, error) {
	var row Entry
	e := tx.Where("project_id=? AND site_id=? AND id=?", project, site, id).Take(&row).Error
	if errors.Is(e, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	return &row, e
}
func (m *Model) RecordTx(tx *gorm.DB, entry *Entry) error { return tx.Create(entry).Error }
func (m *Model) UpdateTx(tx *gorm.DB, c *Card) error {
	r := tx.Model(&Card{}).Where("project_id=? AND site_id=? AND id=?", c.ProjectID, c.SiteID, c.ID).Select("balance", "funded", "frozen", "expires_at", "update_time").Updates(c)
	if r.Error != nil {
		return r.Error
	}
	if r.RowsAffected != 1 {
		return gorm.ErrRecordNotFound
	}
	return nil
}

type Totals struct{ Charged, Refunded int64 }

func (m *Model) OrderTotalsTx(tx *gorm.DB, c *Card, order uint64) (Totals, error) {
	var sums Totals
	e := tx.Model(&Entry{}).Select("COALESCE(-SUM(delta) FILTER (WHERE kind='charge'),0) AS charged, COALESCE(SUM(delta) FILTER (WHERE kind='refund'),0) AS refunded").Where("project_id=? AND site_id=? AND card_id=? AND order_id=?", c.ProjectID, c.SiteID, c.ID, order).Scan(&sums).Error
	return sums, e
}
func (m *Model) Available(ctx context.Context, project, site string, user uint64, currency string, amount int64, at time.Time) ([]Card, error) {
	var rows []Card
	err := rls.InProjectScope(ctx, m.db, project, func(tx *gorm.DB) error {
		return tx.Model(&Card{}).Select("id,name").Where("project_id=? AND site_id=? AND user_id=? AND currency=? AND balance>=? AND NOT frozen AND expires_at>?", project, site, user, currency, amount, at).Order("expires_at,id").Limit(100).Find(&rows).Error
	})
	return rows, err
}

type Filter struct {
	ProjectID, SiteID, CardID string
	UserID                    uint64
}
type Summary struct {
	Currency                                                   string
	Count, Issued, Funded, Balance, Expired, Frozen, Available int64
}
type Overview struct {
	Summary []Summary
	Cards   []Card
	Entries []Entry
}

// Overview 对余额与最近流水使用同一快照，避免并发入账导致前后不一致。
func (m *Model) Overview(ctx context.Context, f Filter, at time.Time, report bool, resolve pagination.Range) (Overview, error) {
	return database.WithTx(ctx, m.db, func(tx *gorm.DB) (Overview, error) {
		var out Overview
		if err := rls.ScopeTx(tx, f.ProjectID); err != nil {
			return out, err
		}
		if report {
			err := tx.Model(&Card{}).Joins("JOIN gift_card_entries issue ON issue.card_id=gift_cards.id AND issue.id=gift_cards.id AND issue.project_id=gift_cards.project_id AND issue.site_id=gift_cards.site_id").
				Select(`gift_cards.currency AS currency, COUNT(*) AS count, SUM(issue.delta) AS issued, SUM(gift_cards.funded) AS funded, SUM(gift_cards.balance) AS balance,
 COALESCE(SUM(gift_cards.balance) FILTER (WHERE gift_cards.expires_at<=?),0) AS expired,
 COALESCE(SUM(gift_cards.balance) FILTER (WHERE gift_cards.expires_at>? AND gift_cards.frozen),0) AS frozen,
 COALESCE(SUM(gift_cards.balance) FILTER (WHERE gift_cards.expires_at>? AND NOT gift_cards.frozen),0) AS available`, at, at, at).
				Where("gift_cards.project_id=? AND gift_cards.site_id=?", f.ProjectID, f.SiteID).Group("gift_cards.currency").Order("gift_cards.currency").Scan(&out.Summary).Error
			if err != nil {
				return out, err
			}
		}
		q := tx.Model(&Card{}).Where("project_id=? AND site_id=?", f.ProjectID, f.SiteID)
		if f.UserID > 0 {
			q = q.Where("user_id=?", f.UserID)
		}
		if f.CardID != "" {
			q = q.Where("id=?", f.CardID)
		}
		var total int64
		if err := q.Count(&total).Error; err != nil {
			return out, err
		}
		offset, limit := resolve(total)
		if err := q.Order("create_time DESC,id").Offset(offset).Limit(limit).Find(&out.Cards).Error; err != nil {
			return out, err
		}
		if len(out.Cards) == 0 {
			return out, nil
		}
		ids := make([]string, 0, len(out.Cards))
		for _, row := range out.Cards {
			ids = append(ids, row.ID)
		}
		err := tx.Where("project_id=? AND site_id=? AND card_id IN ?", f.ProjectID, f.SiteID, ids).Order("create_time DESC,id").Limit(50).Find(&out.Entries).Error
		return out, err
	}, &sql.TxOptions{Isolation: sql.LevelRepeatableRead, ReadOnly: true})
}
