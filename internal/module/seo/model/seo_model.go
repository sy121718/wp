package seomodel

import (
	"context"
	"database/sql/driver"
	"errors"
	"time"

	"gorm.io/gorm"

	json "go_wp/pkg/jsonx"
)

const tableSeoConnections = "seo_provider_connections"

// JSONMap 是 jsonb 列的读写形状。
type JSONMap map[string]any

func (j JSONMap) Value() (driver.Value, error) {
	if j == nil {
		return nil, nil
	}
	return json.Marshal(j)
}

func (j *JSONMap) Scan(value any) error {
	if value == nil {
		*j = nil
		return nil
	}
	raw, ok := value.([]byte)
	if !ok {
		return errors.New("JSONMap Scan: 类型不是 []byte")
	}
	return json.Unmarshal(raw, j)
}

// Connection 是 Google/DataForSEO 的全局连接记录。
type Connection struct {
	ID                   int64      `gorm:"column:id;primaryKey"`
	Provider             string     `gorm:"column:provider"`
	AccountEmail         string     `gorm:"column:account_email"`
	PublicConfig         JSONMap    `gorm:"column:public_config;type:jsonb"`
	CredentialCiphertext string     `gorm:"column:credential_ciphertext"`
	Status               string     `gorm:"column:status"`
	TokenExpiresAt       *time.Time `gorm:"column:token_expires_at"`
	LastRefreshedAt      *time.Time `gorm:"column:last_refreshed_at"`
	Version              int64      `gorm:"column:version"`
	CreateTime           time.Time  `gorm:"column:create_time"`
	UpdateTime           time.Time  `gorm:"column:update_time"`
}

// TableName 返回连接表名。
func (Connection) TableName() string { return tableSeoConnections }

// Model 是本模块表访问单元。
type Model struct {
	db *gorm.DB
}

// New 构造 model；db 由组合根注入。
func New(db *gorm.DB) *Model { return &Model{db: db} }

// GetConnection 读取某个 provider 的连接。
func (m *Model) GetConnection(ctx context.Context, provider string) (*Connection, error) {
	var row Connection
	err := m.db.WithContext(ctx).Where("provider = ?", provider).First(&row).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &row, nil
}

// UpsertConnection 按 provider 写入或更新连接；更新保留创建时间并递增版本。
func (m *Model) UpsertConnection(ctx context.Context, c *Connection) error {
	existing, err := m.GetConnection(ctx, c.Provider)
	if err != nil {
		return err
	}
	if existing == nil {
		return m.db.WithContext(ctx).Create(c).Error
	}
	updates := map[string]any{
		"account_email":         c.AccountEmail,
		"public_config":         c.PublicConfig,
		"credential_ciphertext": c.CredentialCiphertext,
		"status":                c.Status,
		"token_expires_at":      c.TokenExpiresAt,
		"last_refreshed_at":     c.LastRefreshedAt,
		"version":               existing.Version + 1,
		"update_time":           time.Now(),
	}
	return m.db.WithContext(ctx).Model(&Connection{}).Where("id = ?", existing.ID).Updates(updates).Error
}

// ExtensionRow 是 pg_extension / pg_available_extensions 的探针结果。
type ExtensionRow struct {
	Extname        string `gorm:"column:extname"`
	Extversion     string `gorm:"column:extversion"`
	DefaultVersion string `gorm:"column:default_version"`
}

// ListInstalledExtensions 读取已启用扩展版本。
func (m *Model) ListInstalledExtensions(ctx context.Context, names []string) ([]ExtensionRow, error) {
	var rows []ExtensionRow
	err := m.db.WithContext(ctx).Table("pg_extension").
		Select("extname, extversion").
		Where("extname IN ?", names).
		Scan(&rows).Error
	return rows, err
}

// ListAvailableExtensions 读取本机可安装扩展版本。
func (m *Model) ListAvailableExtensions(ctx context.Context, names []string) ([]ExtensionRow, error) {
	var rows []ExtensionRow
	err := m.db.WithContext(ctx).Table("pg_available_extensions").
		Select("name AS extname, default_version").
		Where("name IN ?", names).
		Scan(&rows).Error
	return rows, err
}
