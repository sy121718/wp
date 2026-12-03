package model

import (
	"context"
	"go_wp/pkg/rls"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
	"time"
)

// Channel 保存工程通道及加密凭证。
type Channel struct {
	ID                                                         string `gorm:"primaryKey"`
	ProjectID, Code, Driver, Title, Description, IconURL, Mode string
	Enabled                                                    bool
	Sort                                                       int
	SupportedCurrencies                                        []string `gorm:"serializer:json"`
	MinAmount, MaxAmount                                       int64
	FeeRateBPS                                                 int `gorm:"column:fee_rate_bps"`
	FeeFixedCents                                              int64
	PublicConfig                                               map[string]any `gorm:"serializer:json"`
	EncryptedSecrets                                           string
	CreateTime, UpdateTime                                     time.Time
}

func (Channel) TableName() string { return "payment_channels" }

// Store 仅访问支付模块表及共享设置审计。
type Store struct{ db *gorm.DB }

// NewStore 组合支付表访问句柄。
func NewStore(db *gorm.DB) *Store { return &Store{db: db} }

// Transaction 在工程作用域执行支付事务。
func (s *Store) Transaction(ctx context.Context, project string, fn func(*gorm.DB) error) error {
	return rls.InProjectScope(ctx, s.db, project, fn)
}

// Channels 读取工程的支付通道。
func (s *Store) Channels(ctx context.Context, project string) ([]Channel, error) {
	return rls.InProjectScopeTx(ctx, s.db, project, func(tx *gorm.DB) (rows []Channel, err error) {
		err = tx.Where("project_id = ?", project).Order("sort, code").Find(&rows).Error
		return
	})
}

// ChannelTx 根据工程和通道码读通道，可在设置更新时加锁。
func (s *Store) ChannelTx(tx *gorm.DB, project, code string, lock bool) (Channel, error) {
	var c Channel
	if lock {
		tx = tx.Clauses(clause.Locking{Strength: "UPDATE"})
	}
	err := tx.Where("project_id = ? AND code = ?", project, code).Take(&c).Error
	return c, err
}

// SaveChannelTx 在设置事务中写入通道。
func (s *Store) SaveChannelTx(tx *gorm.DB, c *Channel) error { return tx.Save(c).Error }
