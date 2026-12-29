package model

import (
	"context"

	"gorm.io/gorm"

	json "go_wp/pkg/jsonx"
)

// UserPreferences 只包含本人可设置的字段。取消勾选和清空字符串时也必须写入。
type UserPreferences struct {
	Theme             *string `json:"theme"`
	Locale            *string `json:"locale"`
	Timezone          *string `json:"timezone"`
	PageSize          int     `json:"page_size"`
	EmailNotify       bool    `json:"email_notify"`
	SmsNotify         bool    `json:"sms_notify"`
	ProfileVisibility string  `json:"profile_visibility"`
	ShowOnline        bool    `json:"show_online"`
}

// GetAccount 一次读取本人账户和偏好。缺省项沿用服务提供的默认值，已有的 false 覆盖默认值。
func (m *UserModel) GetAccount(ctx context.Context, id uint64, defaults UserPreferences) (*UserEntity, UserPreferences, error) {
	var row struct {
		UserEntity
		Preferences []byte
	}
	err := m.DB(ctx).Select("id, username, email, email_verified_at, nickname, display_name, avatar, status, registered_at, last_login_time, last_login_ip, last_login_location, meta->'preferences' AS preferences").
		Where("id = ?", id).Take(&row).Error
	if err != nil {
		return nil, UserPreferences{}, err
	}
	if len(row.Preferences) != 0 {
		if err := json.Unmarshal(row.Preferences, &defaults); err != nil {
			return nil, UserPreferences{}, err
		}
	}
	return &row.UserEntity, defaults, nil
}

// UpdatePreferences 在当前行上合并偏好，保留首次设置时间、其他私有字段和业务 metadata。
func (m *UserModel) UpdatePreferences(ctx context.Context, id uint64, pref UserPreferences) error {
	raw, err := json.Marshal(pref)
	if err != nil {
		return err
	}
	value := gorm.Expr(`jsonb_set(meta, '{preferences}',
		jsonb_build_object('create_time', CURRENT_TIMESTAMP) ||
		COALESCE(meta->'preferences', '{}'::jsonb) || ?::jsonb ||
		jsonb_build_object('update_time', CURRENT_TIMESTAMP))`, string(raw))
	result := m.db.WithContext(ctx).Model(&UserEntity{}).Where("id = ?", id).UpdateColumn("meta", value)
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected == 0 {
		return gorm.ErrRecordNotFound
	}
	return nil
}
