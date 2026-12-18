package livechatmodel

import (
	"context"
	"errors"
	"strings"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"go_wp/pkg/rls"
)

// SettingsEntity 对应 public.livechat_settings 表。
type SettingsEntity struct {
	ProjectID              string    `gorm:"column:project_id;primaryKey"`
	Enabled                bool      `gorm:"column:enabled"`
	WidgetTitle            string    `gorm:"column:widget_title"`
	WelcomeText            string    `gorm:"column:welcome_text"`
	ThemeColor             string    `gorm:"column:theme_color"`
	Position               string    `gorm:"column:position"`
	HandoffEnabled         bool      `gorm:"column:handoff_enabled"`
	RoleCode               string    `gorm:"column:role_code"`
	FirstReplyTimeoutSec   int       `gorm:"column:first_reply_timeout_sec"`
	MaxConcurrent          int       `gorm:"column:max_concurrent"`
	MaxConsecutiveTimeouts int       `gorm:"column:max_consecutive_timeouts"`
	DailyAITokenBudget     int       `gorm:"column:daily_ai_token_budget"`
	HandoffKeywordsJSON    []byte    `gorm:"column:handoff_keywords_json"`
	SystemPrompt           string    `gorm:"column:system_prompt"`
	UpdatedAt              time.Time `gorm:"column:update_time"`
}

func (SettingsEntity) TableName() string { return "livechat_settings" }

// SettingsModel 封装 livechat_settings 表的 RLS 作用域读写原语。
type SettingsModel struct {
	db *gorm.DB
}

func NewSettingsModel(db *gorm.DB) *SettingsModel { return &SettingsModel{db: db} }

func (m *SettingsModel) Get(ctx context.Context, projectID string) (*SettingsEntity, error) {
	if m == nil || m.db == nil {
		return nil, errors.New("livechat: db unavailable")
	}
	pid := strings.TrimSpace(projectID)
	var e SettingsEntity
	err := rls.InProjectScope(ctx, m.db, pid, func(tx *gorm.DB) error {
		return tx.Where("project_id = ?", pid).First(&e).Error
	})
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	return &e, nil
}

func (m *SettingsModel) Upsert(ctx context.Context, projectID string, e *SettingsEntity) error {
	if m == nil || m.db == nil || e == nil {
		return errors.New("livechat: db unavailable")
	}
	pid := strings.TrimSpace(projectID)
	return rls.InProjectScope(ctx, m.db, pid, func(tx *gorm.DB) error {
		return tx.Clauses(clause.OnConflict{
			Columns: []clause.Column{{Name: "project_id"}},
			DoUpdates: clause.AssignmentColumns([]string{
				"enabled", "widget_title", "welcome_text", "theme_color", "position",
				"handoff_enabled", "role_code", "first_reply_timeout_sec", "max_concurrent",
				"max_consecutive_timeouts", "daily_ai_token_budget", "handoff_keywords_json",
				"system_prompt", "update_time",
			}),
		}).Create(e).Error
	})
}
