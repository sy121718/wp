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

// AdminBindingEntity 对应 public.im_admin_bindings 表。
type AdminBindingEntity struct {
	ID             int64     `gorm:"column:id;primaryKey;autoIncrement"`
	BotID          string    `gorm:"column:bot_id"`
	ExternalUserID string    `gorm:"column:external_user_id"`
	ExternalName   string    `gorm:"column:external_name"`
	AdminUserID    uint64    `gorm:"column:admin_user_id"`
	AllowWrite     bool      `gorm:"column:allow_write"`
	Status         int       `gorm:"column:status"`
	CreatedAt      time.Time `gorm:"column:create_time"`
	UpdatedAt      time.Time `gorm:"column:update_time"`
}

func (AdminBindingEntity) TableName() string { return "im_admin_bindings" }

// AdminBindingModel 封装 im_admin_bindings 表的原子读写原语。
type AdminBindingModel struct {
	db *gorm.DB
}

func NewAdminBindingModel(db *gorm.DB) *AdminBindingModel { return &AdminBindingModel{db: db} }

func (m *AdminBindingModel) InTx(ctx context.Context, fn func(tx *gorm.DB) error) error {
	if m == nil || m.db == nil {
		return errors.New("imbot: db unavailable")
	}
	_, err := database.WithTx(ctx, m.db, func(tx *gorm.DB) (struct{}, error) {
		return struct{}{}, fn(tx)
	})
	return err
}

func (m *AdminBindingModel) List(ctx context.Context) ([]*AdminBindingEntity, error) {
	if m == nil || m.db == nil {
		return nil, errors.New("imbot: db unavailable")
	}
	var list []*AdminBindingEntity
	err := m.db.WithContext(ctx).
		Joins("JOIN im_bots b ON b.id = im_admin_bindings.bot_id AND b.deleted_at IS NULL").
		Order("im_admin_bindings.create_time DESC, im_admin_bindings.id DESC").
		Find(&list).Error
	return list, err
}

func (m *AdminBindingModel) ListByAdmin(ctx context.Context, adminUserID uint64) ([]*AdminBindingEntity, error) {
	if m == nil || m.db == nil {
		return nil, errors.New("imbot: db unavailable")
	}
	var list []*AdminBindingEntity
	err := m.db.WithContext(ctx).
		Joins("JOIN im_bots b ON b.id = im_admin_bindings.bot_id AND b.deleted_at IS NULL").
		Where("im_admin_bindings.admin_user_id = ?", adminUserID).
		Order("im_admin_bindings.create_time DESC, im_admin_bindings.id DESC").
		Find(&list).Error
	return list, err
}

func (m *AdminBindingModel) GetByID(ctx context.Context, id int64) (*AdminBindingEntity, error) {
	if m == nil || m.db == nil {
		return nil, errors.New("imbot: db unavailable")
	}
	var e AdminBindingEntity
	if err := m.db.WithContext(ctx).Where("id = ?", id).First(&e).Error; err != nil {
		return nil, err
	}
	return &e, nil
}

func (m *AdminBindingModel) GetByExternal(ctx context.Context, botID, externalUserID string) (*AdminBindingEntity, error) {
	if m == nil || m.db == nil {
		return nil, errors.New("imbot: db unavailable")
	}
	var e AdminBindingEntity
	err := m.db.WithContext(ctx).
		Joins("JOIN im_bots b ON b.id = im_admin_bindings.bot_id AND b.deleted_at IS NULL").
		Where("im_admin_bindings.bot_id = ? AND im_admin_bindings.external_user_id = ? AND im_admin_bindings.status = ?", strings.TrimSpace(botID), strings.TrimSpace(externalUserID), 1).
		First(&e).Error
	if err != nil {
		return nil, err
	}
	return &e, nil
}

func (m *AdminBindingModel) GetByExternalAnyTx(ctx context.Context, tx *gorm.DB, botID, externalUserID string) (*AdminBindingEntity, error) {
	db := tx
	if db == nil {
		db = m.db
	}
	if db == nil {
		return nil, errors.New("imbot: db unavailable")
	}
	var e AdminBindingEntity
	q := db.WithContext(ctx)
	if tx != nil {
		q = q.Clauses(clause.Locking{Strength: "UPDATE"})
	}
	err := q.Where("bot_id = ? AND external_user_id = ?", strings.TrimSpace(botID), strings.TrimSpace(externalUserID)).
		First(&e).Error
	if err != nil {
		return nil, err
	}
	return &e, nil
}

func (m *AdminBindingModel) Upsert(ctx context.Context, e *AdminBindingEntity) error {
	return m.UpsertTx(ctx, m.db, e)
}

func (m *AdminBindingModel) UpsertTx(ctx context.Context, tx *gorm.DB, e *AdminBindingEntity) error {
	db := tx
	if db == nil {
		db = m.db
	}
	if db == nil {
		return errors.New("imbot: db unavailable")
	}
	return db.WithContext(ctx).
		Clauses(clause.OnConflict{
			Columns: []clause.Column{{Name: "bot_id"}, {Name: "external_user_id"}},
			DoUpdates: clause.AssignmentColumns([]string{
				"external_name", "admin_user_id", "allow_write", "status", "update_time",
			}),
		}).
		Create(e).Error
}

func (m *AdminBindingModel) DeleteByID(ctx context.Context, id int64) (int64, error) {
	if m == nil || m.db == nil {
		return 0, errors.New("imbot: db unavailable")
	}
	res := m.db.WithContext(ctx).Where("id = ?", id).Delete(&AdminBindingEntity{})
	return res.RowsAffected, res.Error
}

func (m *AdminBindingModel) DeleteByBotTx(ctx context.Context, tx *gorm.DB, botID string) (int64, error) {
	db := tx
	if db == nil {
		db = m.db
	}
	if db == nil {
		return 0, errors.New("imbot: db unavailable")
	}
	res := db.WithContext(ctx).Where("bot_id = ?", strings.TrimSpace(botID)).Delete(&AdminBindingEntity{})
	return res.RowsAffected, res.Error
}
