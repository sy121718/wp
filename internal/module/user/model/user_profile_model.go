package model

import (
	"context"
	"time"

	"gorm.io/gorm"

	json "go_wp/pkg/jsonx"
)

// UserProfile 只包含可替换的资料字段。清空值写为 null，生日沿用日期格式。
type UserProfile struct {
	FirstName *string `json:"first_name"`
	LastName  *string `json:"last_name"`
	Gender    int     `json:"gender"`
	Birthday  *string `json:"birthday"`
	Bio       *string `json:"bio"`
	Website   *string `json:"website"`
	Locale    *string `json:"locale"`
	Timezone  *string `json:"timezone"`
	Country   *string `json:"country"`
	Province  *string `json:"province"`
	City      *string `json:"city"`
	Address   *string `json:"address"`
	Postcode  *string `json:"postcode"`
	Phone     *string `json:"phone"`
	Company   *string `json:"company"`
}

// UserAccount 仅用于已核验本人身份的账户读取，普通用户实体不携带私有列。
type UserAccount struct {
	UserEntity
	Profile     UserProfile
	Preferences UserPreferences
}

// GetAccount 一次读取本人账户、资料和偏好。缺省项沿用服务提供的默认值。
func (m *UserModel) GetAccount(ctx context.Context, id uint64, defaults UserPreferences) (*UserAccount, error) {
	var row struct {
		UserEntity
		Profile, Preferences []byte
	}
	err := m.DB(ctx).Select(`id, username, email, email_verified_at, nickname, display_name, avatar, status,
		registered_at, last_login_time, last_login_ip, last_login_location,
		item->'profile' AS profile, meta->'preferences' AS preferences`).
		Where("id = ?", id).Take(&row).Error
	if err != nil {
		return nil, err
	}
	account := &UserAccount{UserEntity: row.UserEntity, Preferences: defaults}
	if len(row.Profile) != 0 {
		if err := json.Unmarshal(row.Profile, &account.Profile); err != nil {
			return nil, err
		}
	}
	if len(row.Preferences) != 0 {
		if err := json.Unmarshal(row.Preferences, &account.Preferences); err != nil {
			return nil, err
		}
	}
	return account, nil
}

// UpdateProfile 同一条语句更新昵称与本人资料，保留资料初建时间和其他私有字段。
func (m *UserModel) UpdateProfile(ctx context.Context, id uint64, nickname *string, profile UserProfile) error {
	raw, err := json.Marshal(profile)
	if err != nil {
		return err
	}
	value := gorm.Expr(`jsonb_set(item, '{profile}',
		jsonb_build_object('create_time', CURRENT_TIMESTAMP) ||
		COALESCE(item->'profile', '{}'::jsonb) || ?::jsonb ||
		jsonb_build_object('update_time', CURRENT_TIMESTAMP))`, string(raw))
	result := m.db.WithContext(ctx).Model(&UserEntity{}).Where("id = ?", id).
		UpdateColumns(map[string]any{"nickname": nickname, "item": value, "update_time": gorm.Expr("CURRENT_TIMESTAMP")})
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected == 0 {
		return gorm.ErrRecordNotFound
	}
	return nil
}

// CreateGuestTx 在订单或独立开户事务里一次插入访客账号及其账单资料。
func (m *UserModel) CreateGuestTx(ctx context.Context, tx *gorm.DB, user *UserEntity, profile UserProfile, now time.Time) error {
	if profile == (UserProfile{}) {
		return m.CreateTx(ctx, tx, user)
	}
	raw, err := json.Marshal(map[string]any{"profile": struct {
		UserProfile
		CreateTime time.Time `json:"create_time"`
		UpdateTime time.Time `json:"update_time"`
	}{profile, now, now}})
	if err != nil {
		return err
	}
	row := struct {
		UserEntity
		Item string
	}{*user, string(raw)}
	if err := tx.WithContext(ctx).Create(&row).Error; err != nil {
		return err
	}
	*user = row.UserEntity
	return nil
}
