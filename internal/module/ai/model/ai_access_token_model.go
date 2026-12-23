package aimodel

import (
	"context"
	"database/sql/driver"
	"errors"
	json "go_wp/pkg/jsonx"
	"time"

	"gorm.io/gorm"
)

const tableNameAIAccessToken = "ai_access_token"

const (
	tokenStatusRevoked int16 = 0
	tokenStatusActive  int16 = 1
)

type StringList []string

func (l StringList) Value() (driver.Value, error) {
	if l == nil {
		return []byte("[]"), nil
	}
	return json.Marshal([]string(l))
}

func (l *StringList) Scan(value any) error {
	if value == nil {
		*l = StringList{}
		return nil
	}
	var raw []byte
	switch v := value.(type) {
	case []byte:
		raw = v
	case string:
		raw = []byte(v)
	default:
		return errors.New("ai_access_token.scopes 列类型不认识")
	}
	if len(raw) == 0 {
		*l = StringList{}
		return nil
	}
	var out []string
	if err := json.Unmarshal(raw, &out); err != nil {
		return err
	}
	*l = StringList(out)
	return nil
}

type AIAccessTokenEntity struct {
	ID int64 `gorm:"column:id;primaryKey"`

	Name   string `gorm:"column:name"`
	UserID int64  `gorm:"column:user_id"`

	TokenPrefix string `gorm:"column:token_prefix"`
	TokenHash   string `gorm:"column:token_hash"`

	Scopes StringList `gorm:"column:scopes;type:jsonb"`

	Status int16 `gorm:"column:status"`

	// Kind 令牌种类：pat（外部长期令牌）｜ acting_as（AI 助手会话级短期代调令牌）。
	Kind string `gorm:"column:kind"`

	// ProjectID 可选绑定工程范围；空表示按用户实时权限跨已授权工程。
	ProjectID string `gorm:"column:project_id"`

	// SessionID 是 kind=acting_as 时关联的 ai_session.id；pat 令牌恒为 0。
	SessionID int64 `gorm:"column:session_id"`

	ExpiresAt    *time.Time `gorm:"column:expires_at"`
	LastUsedTime *time.Time `gorm:"column:last_used_time"`
	RevokedTime  *time.Time `gorm:"column:revoked_time"`
	CreateTime   time.Time  `gorm:"column:create_time;autoCreateTime"`
	UpdateTime   time.Time  `gorm:"column:update_time;autoUpdateTime"`
}

func (AIAccessTokenEntity) TableName() string { return tableNameAIAccessToken }

type AccessTokenModel struct {
	db *gorm.DB
}

func NewAccessTokenModel(db *gorm.DB) *AccessTokenModel { return &AccessTokenModel{db: db} }

func (m *AccessTokenModel) tokens(ctx context.Context) *gorm.DB {
	return m.db.WithContext(ctx).Model(&AIAccessTokenEntity{})
}

func (m *AccessTokenModel) Insert(ctx context.Context, e *AIAccessTokenEntity) error {
	if e == nil {
		return nil
	}
	return m.tokens(ctx).Create(e).Error
}

func (m *AccessTokenModel) FindByHash(ctx context.Context, hash string) (*AIAccessTokenEntity, error) {
	if hash == "" {
		return nil, nil
	}
	var row AIAccessTokenEntity
	err := m.tokens(ctx).Where("token_hash = ?", hash).Take(&row).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &row, nil
}

func (m *AccessTokenModel) List(ctx context.Context, userID int64, limit int) (rows []AIAccessTokenEntity, err error) {
	if limit <= 0 {
		limit = 50
	}
	q := m.tokens(ctx).Where("kind <> ?", "acting_as")
	if userID > 0 {
		q = q.Where("user_id = ?", userID)
	}
	err = q.Order("id DESC").Limit(limit).Find(&rows).Error
	return rows, err
}

// FindByID 按主键读一把令牌（含已撤销的）。
//
// 撤销后要把"吊销之后的事实"交回前端，不能靠 List(limit) 去翻 —— 那把令牌可能
// 排在第 limit 之外，于是页面拿到空 item 却以为成功。这里按 id 精确取。
func (m *AccessTokenModel) FindByID(ctx context.Context, id int64) (*AIAccessTokenEntity, error) {
	if id <= 0 {
		return nil, nil
	}
	var row AIAccessTokenEntity
	err := m.tokens(ctx).Where("id = ?", id).Take(&row).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &row, nil
}

func (m *AccessTokenModel) Revoke(ctx context.Context, id int64) (int64, error) {
	if id <= 0 {
		return 0, nil
	}
	res := m.tokens(ctx).Where("id = ? AND status = ?", id, tokenStatusActive).
		Updates(map[string]any{"status": tokenStatusRevoked, "revoked_time": time.Now()})
	return res.RowsAffected, res.Error
}

// PurgeRevoked 物理删除已撤销的令牌：撤销行留着的唯一用途是「可审计」，
// 但它们在列表里只是噪声（永远不可用），所以给一个显式清理动作而不是自动清。
// userID > 0 时只清该用户的；0 表示全站（仅超管入口会这么传）。
func (m *AccessTokenModel) PurgeRevoked(ctx context.Context, userID int64) (int64, error) {
	q := m.tokens(ctx).Where("status = ?", tokenStatusRevoked)
	if userID > 0 {
		q = q.Where("user_id = ?", userID)
	}
	res := q.Delete(&AIAccessTokenEntity{})
	return res.RowsAffected, res.Error
}

func (m *AccessTokenModel) TouchUsed(ctx context.Context, id int64) error {
	if id <= 0 {
		return nil
	}
	return m.tokens(ctx).Where("id = ?", id).
		Update("last_used_time", time.Now()).Error
}

func (m *AccessTokenModel) PurgeExpiredActingAs(ctx context.Context, cutoff time.Time) error {
	return m.tokens(ctx).Where("kind=? AND expires_at <= ?", "acting_as", cutoff).Delete(&AIAccessTokenEntity{}).Error
}
