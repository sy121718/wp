package model

import (
	"context"
	"errors"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// UserPreferenceEntity 保存用户的实际选择；布尔字段不能用 GORM 的默认 true 覆盖取消勾选。
type UserPreferenceEntity struct {
	ID          uint64  `gorm:"column:id;primaryKey"`
	UserID      uint64  `gorm:"column:user_id;uniqueIndex"`
	Theme       *string `gorm:"column:theme"`
	Locale      *string `gorm:"column:locale"`
	Timezone    *string `gorm:"column:timezone"`
	PageSize    int     `gorm:"column:page_size;default:20"`
	EmailNotify bool    `gorm:"column:email_notify"`
	SmsNotify   bool    `gorm:"column:sms_notify;default:false"`

	ProfileVisibility string     `gorm:"column:profile_visibility;default:public"`
	ShowOnline        bool       `gorm:"column:show_online"`
	CreateTime        *time.Time `gorm:"column:create_time;autoCreateTime"`
	UpdateTime        *time.Time `gorm:"column:update_time"`
}

func (UserPreferenceEntity) TableName() string { return "user_preferences" }

type UserPreferenceModel struct{ db *gorm.DB }

func NewUserPreferenceModel(db *gorm.DB) *UserPreferenceModel { return &UserPreferenceModel{db: db} }

func (m *UserPreferenceModel) DB(ctx context.Context) *gorm.DB {
	return m.db.WithContext(ctx).Model(&UserPreferenceEntity{})
}

func (m *UserPreferenceModel) GetByUserID(ctx context.Context, userID uint64) (e *UserPreferenceEntity, err error) {
	e = &UserPreferenceEntity{}
	err = m.DB(ctx).Where("user_id = ?", userID).First(e).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	return e, err
}

func (m *UserPreferenceModel) Upsert(ctx context.Context, e *UserPreferenceEntity) (err error) {
	return m.db.WithContext(ctx).Clauses(clause.OnConflict{
		Columns: []clause.Column{{Name: "user_id"}},
		DoUpdates: clause.AssignmentColumns([]string{
			"theme", "locale", "timezone", "page_size", "email_notify",
			"sms_notify", "profile_visibility", "show_online", "update_time",
		}),
	}).Create(e).Error
}
