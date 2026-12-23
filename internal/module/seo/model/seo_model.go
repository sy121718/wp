package seomodel

import (
	"context"
	"database/sql/driver"
	"errors"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	json "go_wp/pkg/jsonx"
	"go_wp/pkg/rls"
)

const (
	tableSeoConnections = "seo_provider_connections"
	tableSeoBindings    = "seo_project_bindings"
)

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
	CreateTime           time.Time  `gorm:"column:create_time;autoCreateTime"`
	UpdateTime           time.Time  `gorm:"column:update_time;autoUpdateTime"`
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
// 传入 Version > 0 时执行版本 CAS，避免并发刷新覆盖断开授权或新配置。
func (m *Model) UpsertConnection(ctx context.Context, c *Connection) error {
	existing, err := m.GetConnection(ctx, c.Provider)
	if err != nil {
		return err
	}
	if existing == nil {
		if c.Version <= 0 {
			c.Version = 1
		}
		return m.db.WithContext(ctx).Create(c).Error
	}
	expectedVersion := existing.Version
	if c.Version > 0 {
		expectedVersion = c.Version
	}
	updates := map[string]any{
		"account_email":         c.AccountEmail,
		"public_config":         c.PublicConfig,
		"credential_ciphertext": c.CredentialCiphertext,
		"status":                c.Status,
		"token_expires_at":      c.TokenExpiresAt,
		"last_refreshed_at":     c.LastRefreshedAt,
		"version":               gorm.Expr("version + 1"),
		"update_time":           time.Now(),
	}
	res := m.db.WithContext(ctx).Model(&Connection{}).
		Where("id = ? AND version = ?", existing.ID, expectedVersion).
		Updates(updates)
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected == 0 {
		return ErrConnectionConflict
	}
	c.Version = expectedVersion + 1
	return nil
}

// ErrConnectionConflict 表示连接记录在读取后已被其他请求修改。
var ErrConnectionConflict = errors.New("seo connection version conflict")

// UpdateConnectionCAS 按 id 与期望 version 原子更新连接，返回是否命中更新。
func (m *Model) UpdateConnectionCAS(ctx context.Context, c *Connection) (bool, error) {
	if c == nil || c.ID <= 0 || c.Version <= 0 {
		return false, ErrConnectionConflict
	}
	updates := map[string]any{
		"account_email":         c.AccountEmail,
		"public_config":         c.PublicConfig,
		"credential_ciphertext": c.CredentialCiphertext,
		"status":                c.Status,
		"token_expires_at":      c.TokenExpiresAt,
		"last_refreshed_at":     c.LastRefreshedAt,
		"version":               gorm.Expr("version + 1"),
		"update_time":           time.Now(),
	}
	res := m.db.WithContext(ctx).Model(&Connection{}).
		Where("id = ? AND version = ?", c.ID, c.Version).
		Updates(updates)
	if res.Error != nil {
		return false, res.Error
	}
	if res.RowsAffected == 0 {
		return false, nil
	}
	c.Version++
	return true, nil
}

// Binding 是工程级 GSC/GA4 属性绑定。
type Binding struct {
	ID         int64      `gorm:"column:id;primaryKey"`
	ProjectID  string     `gorm:"column:project_id"`
	Provider   string     `gorm:"column:provider"`
	Property   string     `gorm:"column:property"`
	Enabled    bool       `gorm:"column:enabled"`
	SyncStatus string     `gorm:"column:sync_status"`
	SyncError  string     `gorm:"column:sync_error"`
	LastSyncAt *time.Time `gorm:"column:last_sync_at"`
	Version    int64      `gorm:"column:version"`
	CreateTime time.Time  `gorm:"column:create_time;autoCreateTime"`
	UpdateTime time.Time  `gorm:"column:update_time;autoUpdateTime"`
}

// TableName 返回工程绑定表名。
func (Binding) TableName() string { return tableSeoBindings }

// GetBindings 在工程作用域内读取绑定。
func (m *Model) GetBindings(ctx context.Context, projectID string) ([]Binding, error) {
	var rows []Binding
	err := rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
		return tx.WithContext(ctx).Where("project_id = ?", projectID).
			Order("provider ASC").Find(&rows).Error
	})
	return rows, err
}

// SaveBindings 在同一个工程作用域事务里幂等写入多项绑定。
func (m *Model) SaveBindings(ctx context.Context, projectID string, values map[string]string) error {
	return rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
		for provider, property := range values {
			row := Binding{
				ProjectID: projectID, Provider: provider, Property: property,
				Enabled: true, SyncStatus: "idle", Version: 1,
			}
			if err := tx.WithContext(ctx).Clauses(clause.OnConflict{
				Columns: []clause.Column{{Name: "project_id"}, {Name: "site_id"}, {Name: "provider"}},
				DoUpdates: clause.Assignments(map[string]any{
					"property":    property,
					"enabled":     true,
					"update_time": time.Now(),
					"version":     gorm.Expr("seo_project_bindings.version + 1"),
				}),
			}).Create(&row).Error; err != nil {
				return err
			}
		}
		return nil
	})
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
