package livechatmodel

import (
	"context"
	"errors"
	"time"

	"go_wp/pkg/database"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// AgentEntity 对应 public.livechat_agents 表。
type AgentEntity struct {
	AdminUserID         uint64     `gorm:"column:admin_user_id;primaryKey"`
	Presence            string     `gorm:"column:presence"`
	MaxConcurrent       int        `gorm:"column:max_concurrent"`
	ConsecutiveTimeouts int        `gorm:"column:consecutive_timeouts"`
	LastActiveAt        *time.Time `gorm:"column:last_active_at"`
	UpdatedAt           time.Time  `gorm:"column:update_time"`
}

func (AgentEntity) TableName() string { return "livechat_agents" }

// AgentModel 封装 livechat_agents 表的原子读写原语。
type AgentModel struct {
	db *gorm.DB
}

func NewAgentModel(db *gorm.DB) *AgentModel { return &AgentModel{db: db} }

func (m *AgentModel) Get(ctx context.Context, adminUserID uint64) (*AgentEntity, error) {
	if m == nil || m.db == nil || adminUserID == 0 {
		return nil, errors.New("livechat: db unavailable")
	}
	var e AgentEntity
	if err := m.db.WithContext(ctx).Where("admin_user_id = ?", adminUserID).First(&e).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	return &e, nil
}

func (m *AgentModel) ListByAdminIDs(ctx context.Context, ids []uint64) (map[uint64]*AgentEntity, error) {
	if m == nil || m.db == nil {
		return nil, errors.New("livechat: db unavailable")
	}
	out := make(map[uint64]*AgentEntity, len(ids))
	if len(ids) == 0 {
		return out, nil
	}
	var rows []*AgentEntity
	if err := m.db.WithContext(ctx).Where("admin_user_id IN ?", ids).Find(&rows).Error; err != nil {
		return nil, err
	}
	for _, r := range rows {
		out[r.AdminUserID] = r
	}
	return out, nil
}

func (m *AgentModel) UpsertPresence(ctx context.Context, adminUserID uint64, presence string, resetTimeouts bool, now time.Time) error {
	if m == nil || m.db == nil || adminUserID == 0 {
		return errors.New("livechat: db unavailable")
	}
	cols := []string{"presence", "last_active_at", "update_time"}
	if resetTimeouts {
		cols = append(cols, "consecutive_timeouts")
	}
	e := &AgentEntity{
		AdminUserID:         adminUserID,
		Presence:            presence,
		ConsecutiveTimeouts: 0,
		LastActiveAt:        &now,
		UpdatedAt:           now,
	}
	return m.db.WithContext(ctx).
		Clauses(clause.OnConflict{
			Columns:   []clause.Column{{Name: "admin_user_id"}},
			DoUpdates: clause.AssignmentColumns(cols),
		}).
		Create(e).Error
}

func (m *AgentModel) RecordTimeout(ctx context.Context, adminUserID uint64, maxConsecutive int, now time.Time) (autoOffline bool, err error) {
	if m == nil || m.db == nil || adminUserID == 0 {
		return false, nil
	}
	autoOffline, err = database.WithTx(ctx, m.db, func(tx *gorm.DB) (bool, error) {
		var offline bool
		var e AgentEntity
		findErr := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
			Where("admin_user_id = ?", adminUserID).First(&e).Error
		if errors.Is(findErr, gorm.ErrRecordNotFound) {
			e = AgentEntity{
				AdminUserID:         adminUserID,
				Presence:            "online",
				ConsecutiveTimeouts: 1,
				UpdatedAt:           now,
			}
			if maxConsecutive > 0 && e.ConsecutiveTimeouts >= maxConsecutive {
				e.Presence = "offline"
				offline = true
			}
			return offline, tx.Create(&e).Error
		}
		if findErr != nil {
			return false, findErr
		}
		e.ConsecutiveTimeouts++
		e.UpdatedAt = now
		if maxConsecutive > 0 && e.ConsecutiveTimeouts >= maxConsecutive {
			e.Presence = "offline"
			offline = true
		}
		return offline, tx.Model(&AgentEntity{}).
			Where("admin_user_id = ?", adminUserID).
			Select("consecutive_timeouts", "presence", "update_time").
			Updates(&e).Error
	})
	return autoOffline, err
}
