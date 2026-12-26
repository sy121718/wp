package imbotmodel

import (
	"context"
	"errors"
	"go_wp/pkg/database"
	"strings"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// BotEntity 对应 public.im_bots 表（无列型 tag，结构唯一来源为 public/schema/tables/im_bots.sql）。
type BotEntity struct {
	ID           string     `gorm:"column:id;primaryKey"`
	Name         string     `gorm:"column:name"`
	Platform     string     `gorm:"column:platform"`
	AppID        string     `gorm:"column:app_id"`
	SecretCipher string     `gorm:"column:secret_cipher"`
	BaseURL      string     `gorm:"column:base_url"`
	Status       int        `gorm:"column:status"`
	Remark       string     `gorm:"column:remark"`
	CreatedAt    time.Time  `gorm:"column:create_time"`
	UpdatedAt    time.Time  `gorm:"column:update_time"`
	DeletedAt    *time.Time `gorm:"column:deleted_at"`
}

func (BotEntity) TableName() string { return "im_bots" }

// BotModel 封装 im_bots 表的原子读写原语。
type BotModel struct {
	db *gorm.DB
}

func NewBotModel(db *gorm.DB) *BotModel { return &BotModel{db: db} }

func (m *BotModel) InTx(ctx context.Context, fn func(tx *gorm.DB) error) error {
	if m == nil || m.db == nil {
		return errors.New("imbot: db unavailable")
	}
	_, err := database.WithTx(ctx, m.db, func(tx *gorm.DB) (struct{}, error) {
		return struct{}{}, fn(tx)
	})
	return err
}

func (m *BotModel) List(ctx context.Context) ([]*BotEntity, error) {
	if m == nil || m.db == nil {
		return nil, errors.New("imbot: db unavailable")
	}
	var list []*BotEntity
	err := m.db.WithContext(ctx).
		Where("deleted_at IS NULL").
		Order("create_time ASC, id ASC").
		Find(&list).Error
	return list, err
}

func (m *BotModel) ListEnabled(ctx context.Context) ([]*BotEntity, error) {
	if m == nil || m.db == nil {
		return nil, errors.New("imbot: db unavailable")
	}
	var list []*BotEntity
	err := m.db.WithContext(ctx).
		Where("deleted_at IS NULL AND status = ?", 1).
		Order("create_time ASC, id ASC").
		Find(&list).Error
	return list, err
}

func (m *BotModel) Get(ctx context.Context, id string) (*BotEntity, error) {
	if m == nil || m.db == nil {
		return nil, errors.New("imbot: db unavailable")
	}
	var e BotEntity
	err := m.db.WithContext(ctx).
		Where("id = ? AND deleted_at IS NULL", strings.TrimSpace(id)).
		First(&e).Error
	if err != nil {
		return nil, err
	}
	return &e, nil
}

func (m *BotModel) GetTx(ctx context.Context, tx *gorm.DB, id string) (*BotEntity, error) {
	db := tx
	if db == nil {
		db = m.db
	}
	if db == nil {
		return nil, errors.New("imbot: db unavailable")
	}
	var e BotEntity
	q := db.WithContext(ctx)
	if tx != nil {
		q = q.Clauses(clause.Locking{Strength: "UPDATE"})
	}
	if err := q.Where("id = ? AND deleted_at IS NULL", strings.TrimSpace(id)).First(&e).Error; err != nil {
		return nil, err
	}
	return &e, nil
}

func (m *BotModel) ExistsNameTx(ctx context.Context, tx *gorm.DB, name, excludeID string) (bool, error) {
	db := tx
	if db == nil {
		db = m.db
	}
	q := db.WithContext(ctx).Model(&BotEntity{}).
		Where("deleted_at IS NULL AND name = ?", strings.TrimSpace(name))
	if strings.TrimSpace(excludeID) != "" {
		q = q.Where("id <> ?", strings.TrimSpace(excludeID))
	}
	var count int64
	if err := q.Count(&count).Error; err != nil {
		return false, err
	}
	return count > 0, nil
}

func (m *BotModel) CreateTx(ctx context.Context, tx *gorm.DB, e *BotEntity) error {
	db := tx
	if db == nil {
		db = m.db
	}
	return db.WithContext(ctx).Create(e).Error
}

func (m *BotModel) UpdateTx(ctx context.Context, tx *gorm.DB, e *BotEntity) (int64, error) {
	db := tx
	if db == nil {
		db = m.db
	}
	res := db.WithContext(ctx).Model(&BotEntity{}).
		Where("id = ? AND deleted_at IS NULL", e.ID).
		Select("name", "platform", "app_id", "secret_cipher", "base_url", "remark", "update_time").
		Updates(e)
	return res.RowsAffected, res.Error
}

func (m *BotModel) UpdateStatusTx(ctx context.Context, tx *gorm.DB, id string, status int, updatedAt time.Time) (int64, error) {
	db := tx
	if db == nil {
		db = m.db
	}
	res := db.WithContext(ctx).Model(&BotEntity{}).
		Where("id = ? AND deleted_at IS NULL", strings.TrimSpace(id)).
		Select("status", "update_time").
		Updates(&BotEntity{Status: status, UpdatedAt: updatedAt})
	return res.RowsAffected, res.Error
}

func (m *BotModel) SoftDeleteTx(ctx context.Context, tx *gorm.DB, id string, deletedAt time.Time) (int64, error) {
	db := tx
	if db == nil {
		db = m.db
	}
	res := db.WithContext(ctx).Model(&BotEntity{}).
		Where("id = ? AND deleted_at IS NULL", strings.TrimSpace(id)).
		Select("deleted_at", "update_time").
		Updates(&BotEntity{DeletedAt: &deletedAt, UpdatedAt: deletedAt})
	return res.RowsAffected, res.Error
}
